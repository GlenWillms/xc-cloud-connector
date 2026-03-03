package connector

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type DiscoveryConfig struct {
	PollingInterval time.Duration
	Filter          ResourceFilter
}

type Discovery struct {
	client  CloudClient
	config  DiscoveryConfig
	mu      sync.RWMutex
	known   map[string]DiscoveredResource
	updates chan []DiscoveredResource
	done    chan struct{}
}

func NewDiscovery(client CloudClient, config DiscoveryConfig) *Discovery {
	if config.PollingInterval == 0 {
		config.PollingInterval = 5 * time.Minute
	}
	return &Discovery{
		client:  client,
		config:  config,
		known:   make(map[string]DiscoveredResource),
		updates: make(chan []DiscoveredResource, 100),
		done:    make(chan struct{}),
	}
}

func (d *Discovery) Start(ctx context.Context) error {
	go d.run(ctx)
	return nil
}

func (d *Discovery) run(ctx context.Context) {
	ticker := time.NewTicker(d.config.PollingInterval)
	defer ticker.Stop()

	d.poll(ctx)

	for {
		select {
		case <-ctx.Done():
			close(d.done)
			return
		case <-ticker.C:
			d.poll(ctx)
		}
	}
}

func (d *Discovery) poll(ctx context.Context) {
	resources, err := d.client.DiscoverResources(ctx, "")
	if err != nil {
		return
	}

	var changes []DiscoveredResource
	d.mu.Lock()
	for _, r := range resources {
		if !d.matchesFilter(r) {
			continue
		}

		key := resourceKey(r)
		if existing, ok := d.known[key]; !ok {
			d.known[key] = r
			changes = append(changes, r)
		} else if !labelsEqual(existing.Labels, r.Labels) {
			d.known[key] = r
			changes = append(changes, r)
		}
	}
	d.mu.Unlock()

	if len(changes) > 0 {
		select {
		case d.updates <- changes:
		default:
		}
	}
}

func (d *Discovery) Stop() {
	close(d.done)
}

func (d *Discovery) Updates() <-chan []DiscoveredResource {
	return d.updates
}

func (d *Discovery) matchesFilter(r DiscoveredResource) bool {
	if len(d.config.Filter.ResourceTypes) > 0 {
		found := false
		for _, rt := range d.config.Filter.ResourceTypes {
			if r.ResourceType == rt {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if len(d.config.Filter.Regions) > 0 {
		found := false
		for _, region := range d.config.Filter.Regions {
			if r.Region == region {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if len(d.config.Filter.Labels) > 0 {
		for k, v := range d.config.Filter.Labels {
			if r.Labels[k] != v {
				return false
			}
		}
	}

	return true
}

func resourceKey(r DiscoveredResource) string {
	return fmt.Sprintf("%s/%s/%s/%s", r.Cloud, r.ResourceType, r.Region, r.ID)
}

func labelsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

type MultiDiscovery struct {
	clients map[CloudProvider]*Discovery
	mu      sync.RWMutex
	updates chan []DiscoveredResource
	done    chan struct{}
}

func NewMultiDiscovery(configs map[CloudProvider]DiscoveryConfig) *MultiDiscovery {
	md := &MultiDiscovery{
		clients: make(map[CloudProvider]*Discovery),
		updates: make(chan []DiscoveredResource, 100),
		done:    make(chan struct{}),
	}
	return md
}

func (md *MultiDiscovery) AddClient(provider CloudProvider, client CloudClient, config DiscoveryConfig) {
	discovery := NewDiscovery(client, config)
	md.mu.Lock()
	md.clients[provider] = discovery
	md.mu.Unlock()
}

func (md *MultiDiscovery) Start(ctx context.Context) error {
	md.mu.RLock()
	defer md.mu.RUnlock()

	for _, d := range md.clients {
		if err := d.Start(ctx); err != nil {
			return err
		}
	}

	go md.mergeUpdates(ctx)
	return nil
}

func (md *MultiDiscovery) mergeUpdates(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			close(md.done)
			return
		default:
			md.mu.RLock()
			for _, d := range md.clients {
				select {
				case changes := <-d.Updates():
					if len(changes) > 0 {
						select {
						case md.updates <- changes:
						default:
						}
					}
				default:
				}
			}
			md.mu.RUnlock()
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func (md *MultiDiscovery) Stop() {
	md.mu.RLock()
	defer md.mu.RUnlock()

	for _, d := range md.clients {
		d.Stop()
	}
	close(md.done)
}

func (md *MultiDiscovery) Updates() <-chan []DiscoveredResource {
	return md.updates
}
