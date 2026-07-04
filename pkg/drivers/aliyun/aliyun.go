package aliyun

import (
	"context"
	"fmt"
	"strings"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	ecs "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"

	"github.com/h2os/onesystem/pkg/drivers"
)

type AliyunProvider struct {
	client   *ecs.Client
	regionID string
}

// NewAliyunProvider creates a new Aliyun ECS provider.
func NewAliyunProvider(accessKeyID, accessKeySecret, regionID string) (*AliyunProvider, error) {
	config := &openapi.Config{
		AccessKeyId:     tea.String(accessKeyID),
		AccessKeySecret: tea.String(accessKeySecret),
	}
	config.Endpoint = tea.String("ecs." + regionID + ".aliyuncs.com")

	client, err := ecs.NewClient(config)
	if err != nil {
		return nil, err
	}

	return &AliyunProvider{
		client:   client,
		regionID: regionID,
	}, nil
}

func (p *AliyunProvider) Name() string {
	return "aliyun"
}

func (p *AliyunProvider) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	request := &ecs.RunInstancesRequest{
		RegionId:     tea.String(p.regionID),
		ImageId:      tea.String(req.Image),
		InstanceType: tea.String(req.Flavor), // Map Flavor -> InstanceType e.g. "ecs.g6.large"
		InstanceName: tea.String(req.Name),
		Amount:       tea.Int32(1),
	}

	// Handle Zone if provided
	if req.Zone != "" {
		request.ZoneId = tea.String(req.Zone)
	}

	// Handle UserData (Cloud-Init)
	if req.UserData != "" {
		request.UserData = tea.String(req.UserData)
	}

	// Handle SSH Key
	if req.SSHKey != "" {
		request.KeyPairName = tea.String(req.SSHKey)
	}

	// Ensure tags are applied
	var tags []*ecs.RunInstancesRequestTag
	for k, v := range req.Labels {
		tags = append(tags, &ecs.RunInstancesRequestTag{
			Key:   tea.String(k),
			Value: tea.String(v),
		})
	}
	request.Tag = tags

	// Call API
	// Note: In a real implementation with Context, we might need a custom tea request or just use the generated one.
	resp, err := p.client.RunInstances(request)
	if err != nil {
		return nil, err
	}

	if len(resp.Body.InstanceIdSets.InstanceIdSet) == 0 {
		return nil, fmt.Errorf("no instance created")
	}

	instanceID := *resp.Body.InstanceIdSets.InstanceIdSet[0]

	// Return a preliminary instance object.
	// To get full details (IPs), we'd typically need to DescribeInstances, but for now behave as Create.
	return &drivers.Instance{
		ID:        instanceID,
		Name:      req.Name,
		Provider:  p.Name(),
		Region:    p.regionID,
		Status:    drivers.InstanceStatusPending,
		CreatedAt: time.Now(),
		Labels:    req.Labels,
	}, nil
}

func (p *AliyunProvider) DeleteInstance(ctx context.Context, id string) error {
	request := &ecs.DeleteInstanceRequest{
		InstanceId: tea.String(id),
		Force:      tea.Bool(true), // Force delete
	}
	_, err := p.client.DeleteInstance(request)
	return err
}

func (p *AliyunProvider) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	request := &ecs.DescribeInstancesRequest{
		RegionId: tea.String(p.regionID),
		PageSize: tea.Int32(100), // Simplify pagination for MVP
	}

	resp, err := p.client.DescribeInstances(request)
	if err != nil {
		return nil, err
	}

	var instances []drivers.Instance
	for _, inst := range resp.Body.Instances.Instance {
		status := mapAliyunStatus(tea.StringValue(inst.Status))

		var publicIP string
		if len(inst.PublicIpAddress.IpAddress) > 0 {
			publicIP = *inst.PublicIpAddress.IpAddress[0]
		}

		instances = append(instances, drivers.Instance{
			ID:        tea.StringValue(inst.InstanceId),
			Name:      tea.StringValue(inst.InstanceName),
			Provider:  p.Name(),
			Region:    tea.StringValue(inst.RegionId),
			Zone:      tea.StringValue(inst.ZoneId),
			Status:    status,
			PublicIP:  publicIP,
			CPU:       int(tea.Int32Value(inst.Cpu)),
			MemoryMB:  int(tea.Int32Value(inst.Memory)),
			CreatedAt: parseAliyunTime(tea.StringValue(inst.CreationTime)),
		})
	}
	return instances, nil
}

func (p *AliyunProvider) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	request := &ecs.DescribeInstancesRequest{
		RegionId:    tea.String(p.regionID),
		InstanceIds: tea.String(fmt.Sprintf("[\"%s\"]", id)),
	}

	resp, err := p.client.DescribeInstances(request)
	if err != nil {
		return nil, err
	}

	if len(resp.Body.Instances.Instance) == 0 {
		return nil, fmt.Errorf("instance not found: %s", id)
	}

	inst := resp.Body.Instances.Instance[0]
	status := mapAliyunStatus(tea.StringValue(inst.Status))

	var publicIP string
	if len(inst.PublicIpAddress.IpAddress) > 0 {
		publicIP = *inst.PublicIpAddress.IpAddress[0]
	}

	return &drivers.Instance{
		ID:        tea.StringValue(inst.InstanceId),
		Name:      tea.StringValue(inst.InstanceName),
		Provider:  p.Name(),
		Region:    tea.StringValue(inst.RegionId),
		Zone:      tea.StringValue(inst.ZoneId),
		Status:    status,
		PublicIP:  publicIP,
		CPU:       int(tea.Int32Value(inst.Cpu)),
		MemoryMB:  int(tea.Int32Value(inst.Memory)),
		CreatedAt: parseAliyunTime(tea.StringValue(inst.CreationTime)),
	}, nil
}

func (p *AliyunProvider) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
	inst, err := p.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}

	if inst.PublicIP == "" {
		return nil, fmt.Errorf("instance has no public IP")
	}

	return &drivers.SSHInfo{
		Hostname: inst.PublicIP,
		Port:     22,
		User:     "root", // Default for Aliyun Linux images usually
	}, nil
}

// Helper functions

func mapAliyunStatus(status string) drivers.InstanceStatus {
	switch strings.ToLower(status) {
	case "running":
		return drivers.InstanceStatusRunning
	case "stopped":
		return drivers.InstanceStatusStopped
	case "starting", "stopping", "pending":
		return drivers.InstanceStatusPending
	default:
		return drivers.InstanceStatusUnknown
	}
}

func parseAliyunTime(t string) time.Time {
	// Aliyun time format: 2024-01-01T12:00Z
	parsed, err := time.Parse("2006-01-02T15:04Z", t)
	if err != nil {
		return time.Now()
	}
	return parsed
}
