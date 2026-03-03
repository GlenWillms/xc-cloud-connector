package connector

import (
	"context"
)

type CloudClient interface {
	Provider() CloudProvider

	DiscoverResources(ctx context.Context, region string) ([]DiscoveredResource, error)

	WatchLabelChanges(ctx context.Context, region string, updates chan<- LabelUpdate) error

	GetCredentials() *CloudCredentials

	Close() error
}

type MultiCloudClient struct {
	clients map[CloudProvider]CloudClient
}

func NewMultiCloudClient(clients map[CloudProvider]CloudClient) *MultiCloudClient {
	return &MultiCloudClient{
		clients: clients,
	}
}

func (m *MultiCloudClient) GetClient(provider CloudProvider) (CloudClient, bool) {
	client, ok := m.clients[provider]
	return client, ok
}

func (m *MultiCloudClient) DiscoverAll(ctx context.Context, region string) ([]DiscoveredResource, error) {
	var allResources []DiscoveredResource

	for provider, client := range m.clients {
		resources, err := client.DiscoverResources(ctx, region)
		if err != nil {
			return nil, err
		}

		for i := range resources {
			resources[i].Cloud = provider
		}
		allResources = append(allResources, resources...)
	}

	return allResources, nil
}

func (m *MultiCloudClient) Close() error {
	for _, client := range m.clients {
		if err := client.Close(); err != nil {
			return err
		}
	}
	return nil
}
