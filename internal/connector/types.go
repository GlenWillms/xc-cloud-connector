package connector

import (
	"time"
)

type CloudProvider string

const (
	CloudProviderAWS   CloudProvider = "aws"
	CloudProviderAzure CloudProvider = "azure"
	CloudProviderGCP   CloudProvider = "gcp"
)

type ResourceType string

const (
	ResourceTypeEC2     ResourceType = "ec2"
	ResourceTypeEKS     ResourceType = "eks"
	ResourceTypeALB     ResourceType = "alb"
	ResourceTypeNLB     ResourceType = "nlb"
	ResourceTypeAzureVM ResourceType = "azure-vm"
	ResourceTypeAKS     ResourceType = "aks"
	ResourceTypeAzureLB ResourceType = "azure-lb"
	ResourceTypeGCPVM   ResourceType = "gcp-vm"
	ResourceTypeGKE     ResourceType = "gke"
	ResourceTypeGCPLB   ResourceType = "gcp-lb"
)

type DiscoveredResource struct {
	ID           string
	Name         string
	Cloud        CloudProvider
	ResourceType ResourceType
	Region       string
	Labels       map[string]string
	Metadata     map[string]interface{}
	DiscoveredAt time.Time
}

type LabelUpdate struct {
	ResourceID   string
	Cloud        CloudProvider
	ResourceType ResourceType
	Region       string
	Action       LabelUpdateAction
	Labels       map[string]string
	Timestamp    time.Time
}

type LabelUpdateAction string

const (
	LabelUpdateActionAdded   LabelUpdateAction = "added"
	LabelUpdateActionUpdated LabelUpdateAction = "updated"
	LabelUpdateActionRemoved LabelUpdateAction = "removed"
)

type CloudCredentials struct {
	Cloud       CloudProvider
	AccountID   string
	Region      string
	AccessKey   string
	SecretKey   string
	TenantID    string
	ProjectID   string
	Credentials []byte
}

type ResourceFilter struct {
	Labels        map[string]string
	ResourceTypes []ResourceType
	Regions       []string
}
