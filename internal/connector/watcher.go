package connector

import (
	"context"
	"sync"
	"time"
)

type WatcherConfig struct {
	PollingInterval time.Duration
	Filter          ResourceFilter
}

type Watcher struct {
	client  CloudClient
	config  WatcherConfig
	updates chan LabelUpdate
	done    chan struct{}
}

func NewWatcher(client CloudClient, config WatcherConfig) *Watcher {
	if config.PollingInterval == 0 {
		config.PollingInterval = 30 * time.Second
	}
	return &Watcher{
		client:  client,
		config:  config,
		updates: make(chan LabelUpdate, 100),
		done:    make(chan struct{}),
	}
}

func (w *Watcher) Start(ctx context.Context) error {
	return w.client.WatchLabelChanges(ctx, "", w.updates)
}

func (w *Watcher) Updates() <-chan LabelUpdate {
	return w.updates
}

func (w *Watcher) Stop() {
	close(w.done)
}

type PollingWatcher struct {
	client  CloudClient
	config  WatcherConfig
	mu      sync.RWMutex
	known   map[string]map[string]string
	updates chan LabelUpdate
	done    chan struct{}
}

func NewPollingWatcher(client CloudClient, config WatcherConfig) *PollingWatcher {
	if config.PollingInterval == 0 {
		config.PollingInterval = 30 * time.Second
	}
	return &PollingWatcher{
		client:  client,
		config:  config,
		known:   make(map[string]map[string]string),
		updates: make(chan LabelUpdate, 100),
		done:    make(chan struct{}),
	}
}

func (pw *PollingWatcher) Start(ctx context.Context) error {
	pw.initialSync(ctx)

	go pw.run(ctx)
	return nil
}

func (pw *PollingWatcher) initialSync(ctx context.Context) {
	resources, err := pw.client.DiscoverResources(ctx, "")
	if err != nil {
		return
	}

	pw.mu.Lock()
	defer pw.mu.Unlock()

	for _, r := range resources {
		if !pw.matchesFilter(r) {
			continue
		}
		key := resourceKey(r)
		pw.known[key] = r.Labels
	}
}

func (pw *PollingWatcher) run(ctx context.Context) {
	ticker := time.NewTicker(pw.config.PollingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			close(pw.done)
			return
		case <-ticker.C:
			pw.poll(ctx)
		}
	}
}

func (pw *PollingWatcher) poll(ctx context.Context) {
	resources, err := pw.client.DiscoverResources(ctx, "")
	if err != nil {
		return
	}

	pw.mu.Lock()
	defer pw.mu.Unlock()

	for _, r := range resources {
		if !pw.matchesFilter(r) {
			continue
		}

		key := resourceKey(r)
		existingLabels, known := pw.known[key]

		if !known {
			pw.known[key] = r.Labels
			select {
			case pw.updates <- LabelUpdate{
				ResourceID:   r.ID,
				Cloud:        r.Cloud,
				ResourceType: r.ResourceType,
				Region:       r.Region,
				Action:       LabelUpdateActionAdded,
				Labels:       r.Labels,
				Timestamp:    time.Now(),
			}:
			default:
			}
			continue
		}

		if !labelsEqual(existingLabels, r.Labels) {
			changes := labelDiff(existingLabels, r.Labels)
			pw.known[key] = r.Labels
			select {
			case pw.updates <- LabelUpdate{
				ResourceID:   r.ID,
				Cloud:        r.Cloud,
				ResourceType: r.ResourceType,
				Region:       r.Region,
				Action:       LabelUpdateActionUpdated,
				Labels:       r.Labels,
				Timestamp:    time.Now(),
			}:
			default:
			}
			_ = changes
		}
	}
}

func (pw *PollingWatcher) matchesFilter(r DiscoveredResource) bool {
	if len(pw.config.Filter.ResourceTypes) > 0 {
		found := false
		for _, rt := range pw.config.Filter.ResourceTypes {
			if r.ResourceType == rt {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if len(pw.config.Filter.Regions) > 0 {
		found := false
		for _, region := range pw.config.Filter.Regions {
			if r.Region == region {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if len(pw.config.Filter.Labels) > 0 {
		for k, v := range pw.config.Filter.Labels {
			if r.Labels[k] != v {
				return false
			}
		}
	}

	return true
}

func (pw *PollingWatcher) Updates() <-chan LabelUpdate {
	return pw.updates
}

func (pw *PollingWatcher) Stop() {
	close(pw.done)
}

func labelDiff(old, new map[string]string) map[string]string {
	changes := make(map[string]string)

	for k, v := range new {
		if old[k] != v {
			changes[k] = v
		}
	}

	for k := range old {
		if _, exists := new[k]; !exists {
			changes[k] = ""
		}
	}

	return changes
}

type MultiWatcher struct {
	watchers map[CloudProvider]*PollingWatcher
	mu       sync.RWMutex
	updates  chan LabelUpdate
	done     chan struct{}
	wg       sync.WaitGroup
}

func NewMultiWatcher() *MultiWatcher {
	return &MultiWatcher{
		watchers: make(map[CloudProvider]*PollingWatcher),
		updates:  make(chan LabelUpdate, 100),
		done:     make(chan struct{}),
	}
}

func (mw *MultiWatcher) AddWatcher(provider CloudProvider, watcher *PollingWatcher) {
	mw.mu.Lock()
	defer mw.mu.Unlock()
	mw.watchers[provider] = watcher
}

func (mw *MultiWatcher) Start(ctx context.Context) error {
	mw.mu.Lock()
	defer mw.mu.Unlock()

	for provider, watcher := range mw.watchers {
		if err := watcher.Start(ctx); err != nil {
			return err
		}
		mw.wg.Add(1)
		go mw.forwardUpdates(provider, watcher)
	}

	return nil
}

func (mw *MultiWatcher) forwardUpdates(provider CloudProvider, watcher *PollingWatcher) {
	defer mw.wg.Done()

	for {
		select {
		case <-mw.done:
			return
		case update, ok := <-watcher.Updates():
			if !ok {
				return
			}
			update.Cloud = provider
			select {
			case mw.updates <- update:
			default:
			}
		}
	}
}

func (mw *MultiWatcher) Stop() {
	mw.mu.Lock()
	defer mw.mu.Unlock()

	close(mw.done)

	for _, watcher := range mw.watchers {
		watcher.Stop()
	}

	mw.wg.Wait()
}

func (mw *MultiWatcher) Updates() <-chan LabelUpdate {
	return mw.updates
}
