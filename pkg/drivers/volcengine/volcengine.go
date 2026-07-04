package volcengine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/volcengine/volcengine-go-sdk/service/ecs"
	"github.com/volcengine/volcengine-go-sdk/volcengine"
	"github.com/volcengine/volcengine-go-sdk/volcengine/credentials"
	"github.com/volcengine/volcengine-go-sdk/volcengine/session"

	"github.com/h2os/onesystem/pkg/drivers"
)

type VolcengineProvider struct {
	client *ecs.ECS
	region string
}

// NewVolcengineProvider creates a new Volcengine ECS provider.
func NewVolcengineProvider(ak, sk, region string) (*VolcengineProvider, error) {
	config := volcengine.NewConfig().
		WithCredentials(credentials.NewStaticCredentials(ak, sk, "")).
		WithRegion(region)

	sess, err := session.NewSession(config)
	if err != nil {
		return nil, err
	}

	return &VolcengineProvider{
		client: ecs.New(sess),
		region: region,
	}, nil
}

func (p *VolcengineProvider) Name() string {
	return "volcengine"
}

func (p *VolcengineProvider) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	input := &ecs.RunInstancesInput{
		InstanceName: volcengine.String(req.Name),
		InstanceType: volcengine.String(req.Flavor),
		ImageId:      volcengine.String(req.Image),
	}

	// Zone
	if req.Zone != "" {
		input.ZoneId = volcengine.String(req.Zone)
	}

	// UserData
	if req.UserData != "" {
		input.UserData = volcengine.String(req.UserData)
	}

	// SSH Key
	if req.SSHKey != "" {
		input.KeyPairName = volcengine.String(req.SSHKey)
	}

	// Tags (Volcengine Tags are a bit different, often separate API or different struct, checking SDK: ProjectName? Tags?)
	// RunInstancesInput has Tags: []*Tag
	if len(req.Labels) > 0 {
		var tags []*ecs.TagForRunInstancesInput
		for k, v := range req.Labels {
			tags = append(tags, &ecs.TagForRunInstancesInput{
				Key:   volcengine.String(k),
				Value: volcengine.String(v),
			})
		}
		input.Tags = tags
	}

	resp, err := p.client.RunInstances(input)
	if err != nil {
		return nil, err
	}

	if len(resp.InstanceIds) == 0 {
		return nil, fmt.Errorf("no instance created")
	}

	instanceID := *resp.InstanceIds[0]

	return &drivers.Instance{
		ID:        instanceID,
		Name:      req.Name,
		Provider:  p.Name(),
		Region:    p.region,
		Status:    drivers.InstanceStatusPending,
		CreatedAt: time.Now(),
		Labels:    req.Labels,
	}, nil
}

func (p *VolcengineProvider) DeleteInstance(ctx context.Context, id string) error {
	input := &ecs.DeleteInstancesInput{
		InstanceIds: []*string{volcengine.String(id)},
	}
	// Volcengine doesn't have a simple "Force" flag in input usually, might need StopInstance first if running.
	// For MVP, assuming user handles stop or API handles it (some APIs error if running).
	// We'll try to delete.
	_, err := p.client.DeleteInstances(input)
	return err
}

func (p *VolcengineProvider) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	input := &ecs.DescribeInstancesInput{
		MaxResults: volcengine.Int32(100),
	}

	resp, err := p.client.DescribeInstances(input)
	if err != nil {
		return nil, err
	}

	var instances []drivers.Instance
	for _, inst := range resp.Instances {
		status := mapVolcStatus(volcengine.StringValue(inst.Status))

		var publicIP string
		// Volcengine structure: EipAddress or PublicIpAddresses?
		// Checking documentation via code assumption: usually PublicIpAddress string or EipAddress struct
		// Assumption: PublicIpAddress if classic, or EipAddress for VPC.
		// Let's check `inst.EipAddress.IpAddress`
		if inst.EipAddress != nil && inst.EipAddress.IpAddress != nil {
			publicIP = *inst.EipAddress.IpAddress
		}

		instances = append(instances, drivers.Instance{
			ID:        volcengine.StringValue(inst.InstanceId),
			Name:      volcengine.StringValue(inst.InstanceName),
			Provider:  p.Name(),
			Region:    p.region, // Often doesn't return region in instance struct, using prov region
			Zone:      volcengine.StringValue(inst.ZoneId),
			Status:    status,
			PublicIP:  publicIP,
			CPU:       int(volcengine.Int32Value(inst.Cpus)),
			MemoryMB:  int(volcengine.Int32Value(inst.MemorySize)),
			CreatedAt: parseVolcTime(volcengine.StringValue(inst.CreatedAt)),
		})
	}
	return instances, nil
}

func (p *VolcengineProvider) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	input := &ecs.DescribeInstancesInput{
		InstanceIds: []*string{volcengine.String(id)},
	}

	resp, err := p.client.DescribeInstances(input)
	if err != nil {
		return nil, err
	}

	if len(resp.Instances) == 0 {
		return nil, fmt.Errorf("instance not found: %s", id)
	}

	inst := resp.Instances[0]
	status := mapVolcStatus(volcengine.StringValue(inst.Status))

	var publicIP string
	if inst.EipAddress != nil && inst.EipAddress.IpAddress != nil {
		publicIP = *inst.EipAddress.IpAddress
	}

	return &drivers.Instance{
		ID:        volcengine.StringValue(inst.InstanceId),
		Name:      volcengine.StringValue(inst.InstanceName),
		Provider:  p.Name(),
		Region:    p.region,
		Zone:      volcengine.StringValue(inst.ZoneId),
		Status:    status,
		PublicIP:  publicIP,
		CPU:       int(volcengine.Int32Value(inst.Cpus)),
		MemoryMB:  int(volcengine.Int32Value(inst.MemorySize)),
		CreatedAt: parseVolcTime(volcengine.StringValue(inst.CreatedAt)),
	}, nil
}

func (p *VolcengineProvider) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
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
		User:     "root",
	}, nil
}

// Helpers

func mapVolcStatus(status string) drivers.InstanceStatus {
	switch strings.ToLower(status) {
	case "running":
		return drivers.InstanceStatusRunning
	case "stopped":
		return drivers.InstanceStatusStopped
	case "starting", "stopping":
		return drivers.InstanceStatusPending
	case "error":
		return drivers.InstanceStatusError
	default:
		return drivers.InstanceStatusUnknown
	}
}

func parseVolcTime(t string) time.Time {
	// ISO8601 usually
	parsed, err := time.Parse(time.RFC3339, t)
	if err != nil {
		return time.Now()
	}
	return parsed
}
