package ctyun

import (
	"context"
	"fmt"

	"github.com/h2os/onesystem/pkg/drivers"
)

type CtyunProvider struct {
	region string
}

func NewCtyunProvider(ak, sk, region string) (*CtyunProvider, error) {
	return &CtyunProvider{
		region: region,
	}, nil
}

func (p *CtyunProvider) Name() string {
	return "ctyun"
}

func (p *CtyunProvider) CreateInstance(ctx context.Context, req drivers.CreateRequest) (*drivers.Instance, error) {
	return nil, fmt.Errorf("ctyun driver not yet implemented (SDK resolution pending)")
}

func (p *CtyunProvider) DeleteInstance(ctx context.Context, id string) error {
	return fmt.Errorf("not implemented")
}

func (p *CtyunProvider) ListInstances(ctx context.Context) ([]drivers.Instance, error) {
	return []drivers.Instance{}, nil
}

func (p *CtyunProvider) GetInstance(ctx context.Context, id string) (*drivers.Instance, error) {
	return nil, fmt.Errorf("not implemented")
}

func (p *CtyunProvider) GetSSHInfo(ctx context.Context, id string) (*drivers.SSHInfo, error) {
	return nil, fmt.Errorf("not implemented")
}
