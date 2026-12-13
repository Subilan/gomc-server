package aliyun

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/alibabacloud-go/tea/dara"
	"github.com/alibabacloud-go/tea/tea"
	vpc20160428 "github.com/alibabacloud-go/vpc-20160428/v6/client"
)

const eipInstanceTypeEcs = "EcsInstance"

// EipClient 是固定公网 IP 流程使用的 VPC API 子集，供测试注入假实现。
type EipClient interface {
	DescribeEipAddressesWithContext(context.Context, *vpc20160428.DescribeEipAddressesRequest, *dara.RuntimeOptions) (*vpc20160428.DescribeEipAddressesResponse, error)
	AssociateEipAddressWithContext(context.Context, *vpc20160428.AssociateEipAddressRequest, *dara.RuntimeOptions) (*vpc20160428.AssociateEipAddressResponse, error)
	UnassociateEipAddressWithContext(context.Context, *vpc20160428.UnassociateEipAddressRequest, *dara.RuntimeOptions) (*vpc20160428.UnassociateEipAddressResponse, error)
}

// EipInfo 是固定公网 IP 流程需要的 EIP 状态字段。
type EipInfo struct {
	AllocationId string
	IpAddress    string
	Status       string
	InstanceId   string
	RegionId     string
}

// ValidateAvailableEip 检查 EIP 是否可以在创建实例前直接绑定。
// 预检不等待 Unassociating；除 Available 外的状态都直接拒绝。
func ValidateAvailableEip(info *EipInfo) error {
	if info == nil {
		return fmt.Errorf("EIP 查询结果为空")
	}
	if info.Status != "Available" {
		detail := fmt.Sprintf("EIP %s 当前状态为 %s，要求状态为 Available", info.AllocationId, info.Status)
		if info.InstanceId != "" {
			detail += fmt.Sprintf("，当前关联实例为 %s", info.InstanceId)
		}
		return fmt.Errorf("%s", detail)
	}
	if strings.TrimSpace(info.IpAddress) == "" {
		return fmt.Errorf("EIP %s 未返回公网 IP 地址", info.AllocationId)
	}
	return nil
}

// DescribeEip 按 Allocation ID 查询 EIP。
func DescribeEip(ctx context.Context, client EipClient, regionId, allocationId string) (*EipInfo, error) {
	if client == nil {
		return nil, fmt.Errorf("vpc client is nil")
	}

	response, err := client.DescribeEipAddressesWithContext(ctx, &vpc20160428.DescribeEipAddressesRequest{
		RegionId:     tea.String(regionId),
		AllocationId: tea.String(allocationId),
		PageSize:     tea.Int32(1),
	}, &dara.RuntimeOptions{})
	if err != nil {
		return nil, fmt.Errorf("查询 EIP %s 失败: %w", allocationId, err)
	}
	if response == nil || response.Body == nil || response.Body.EipAddresses == nil {
		return nil, fmt.Errorf("查询 EIP %s 未返回结果", allocationId)
	}

	for _, item := range response.Body.EipAddresses.EipAddress {
		if item == nil || tea.StringValue(item.AllocationId) != allocationId {
			continue
		}
		return &EipInfo{
			AllocationId: tea.StringValue(item.AllocationId),
			IpAddress:    tea.StringValue(item.IpAddress),
			Status:       tea.StringValue(item.Status),
			InstanceId:   tea.StringValue(item.InstanceId),
			RegionId:     tea.StringValue(item.RegionId),
		}, nil
	}

	return nil, fmt.Errorf("未找到 EIP %s", allocationId)
}

// AssociateEip 将 EIP 关联到 ECS 实例。该 API 是异步操作。
func AssociateEip(ctx context.Context, client EipClient, regionId, allocationId, instanceId string) error {
	if client == nil {
		return fmt.Errorf("vpc client is nil")
	}

	_, err := client.AssociateEipAddressWithContext(ctx, &vpc20160428.AssociateEipAddressRequest{
		RegionId:     tea.String(regionId),
		AllocationId: tea.String(allocationId),
		InstanceId:   tea.String(instanceId),
		InstanceType: tea.String(eipInstanceTypeEcs),
	}, &dara.RuntimeOptions{})
	if err != nil {
		return fmt.Errorf("绑定 EIP %s 到实例 %s 失败: %w", allocationId, instanceId, err)
	}
	return nil
}

// WaitForEipInUse 等待 EIP 完成异步绑定。onPoll 可以为每次查询提供进度。
func WaitForEipInUse(ctx context.Context, client EipClient, regionId, allocationId, instanceId string, interval time.Duration, onPoll func(*EipInfo)) (*EipInfo, error) {
	if interval <= 0 {
		return nil, fmt.Errorf("EIP 轮询间隔必须大于 0")
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("等待 EIP %s 绑定完成失败: %w", allocationId, ctx.Err())
		case <-ticker.C:
		}

		info, err := DescribeEip(ctx, client, regionId, allocationId)
		if err != nil {
			return nil, err
		}
		if onPoll != nil {
			onPoll(info)
		}

		switch info.Status {
		case "Associating":
			continue
		case "InUse":
			if info.InstanceId != instanceId {
				return nil, fmt.Errorf("EIP %s 已关联到其他实例 %s", allocationId, info.InstanceId)
			}
			if strings.TrimSpace(info.IpAddress) == "" {
				return nil, fmt.Errorf("EIP %s 已绑定但未返回公网 IP 地址", allocationId)
			}
			return info, nil
		case "Available":
			return nil, fmt.Errorf("EIP %s 绑定未生效，当前状态为 Available", allocationId)
		default:
			return nil, fmt.Errorf("EIP %s 绑定期间进入异常状态 %s", allocationId, info.Status)
		}
	}
}

// UnassociateEip 解除 EIP 与 ECS 实例的关联。该操作不会释放 EIP。
func UnassociateEip(ctx context.Context, client EipClient, regionId, allocationId, instanceId string) error {
	if client == nil {
		return fmt.Errorf("vpc client is nil")
	}

	_, err := client.UnassociateEipAddressWithContext(ctx, &vpc20160428.UnassociateEipAddressRequest{
		RegionId:     tea.String(regionId),
		AllocationId: tea.String(allocationId),
		InstanceId:   tea.String(instanceId),
		InstanceType: tea.String(eipInstanceTypeEcs),
	}, &dara.RuntimeOptions{})
	if err != nil {
		return fmt.Errorf("解绑 EIP %s 与实例 %s 失败: %w", allocationId, instanceId, err)
	}
	return nil
}
