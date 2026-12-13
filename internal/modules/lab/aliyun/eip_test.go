package aliyun

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alibabacloud-go/tea/dara"
	"github.com/alibabacloud-go/tea/tea"
	vpc20160428 "github.com/alibabacloud-go/vpc-20160428/v6/client"
)

type fakeEipClient struct {
	describeResponses  []*vpc20160428.DescribeEipAddressesResponse
	describeErr        error
	associateRequest   *vpc20160428.AssociateEipAddressRequest
	unassociateRequest *vpc20160428.UnassociateEipAddressRequest
}

func (f *fakeEipClient) DescribeEipAddressesWithContext(_ context.Context, _ *vpc20160428.DescribeEipAddressesRequest, _ *dara.RuntimeOptions) (*vpc20160428.DescribeEipAddressesResponse, error) {
	if f.describeErr != nil {
		return nil, f.describeErr
	}
	if len(f.describeResponses) == 0 {
		return nil, errors.New("no describe response")
	}
	response := f.describeResponses[0]
	f.describeResponses = f.describeResponses[1:]
	return response, nil
}

func (f *fakeEipClient) AssociateEipAddressWithContext(_ context.Context, request *vpc20160428.AssociateEipAddressRequest, _ *dara.RuntimeOptions) (*vpc20160428.AssociateEipAddressResponse, error) {
	f.associateRequest = request
	return &vpc20160428.AssociateEipAddressResponse{}, nil
}

func (f *fakeEipClient) UnassociateEipAddressWithContext(_ context.Context, request *vpc20160428.UnassociateEipAddressRequest, _ *dara.RuntimeOptions) (*vpc20160428.UnassociateEipAddressResponse, error) {
	f.unassociateRequest = request
	return &vpc20160428.UnassociateEipAddressResponse{}, nil
}

func eipDescribeResponse(allocationId, ipAddress, status, instanceId string) *vpc20160428.DescribeEipAddressesResponse {
	return &vpc20160428.DescribeEipAddressesResponse{
		Body: &vpc20160428.DescribeEipAddressesResponseBody{
			EipAddresses: &vpc20160428.DescribeEipAddressesResponseBodyEipAddresses{
				EipAddress: []*vpc20160428.DescribeEipAddressesResponseBodyEipAddressesEipAddress{
					{
						AllocationId: tea.String(allocationId),
						IpAddress:    tea.String(ipAddress),
						Status:       tea.String(status),
						InstanceId:   tea.String(instanceId),
					},
				},
			},
		},
	}
}

func TestValidateAvailableEipIsStrict(t *testing.T) {
	if err := ValidateAvailableEip(&EipInfo{AllocationId: "eip-test", IpAddress: "203.0.113.10", Status: "Available"}); err != nil {
		t.Fatalf("Available EIP should pass: %v", err)
	}

	for _, status := range []string{"Unassociating", "Associating", "InUse"} {
		err := ValidateAvailableEip(&EipInfo{
			AllocationId: "eip-test",
			IpAddress:    "203.0.113.10",
			Status:       status,
			InstanceId:   "i-old",
		})
		if err == nil {
			t.Fatalf("status %s should be rejected", status)
		}
	}
}

func TestDescribeEipReturnsMatchingAllocation(t *testing.T) {
	client := &fakeEipClient{describeResponses: []*vpc20160428.DescribeEipAddressesResponse{
		eipDescribeResponse("eip-test", "203.0.113.10", "Available", ""),
	}}

	info, err := DescribeEip(context.Background(), client, "cn-shenzhen", "eip-test")
	if err != nil {
		t.Fatal(err)
	}
	if info.IpAddress != "203.0.113.10" || info.Status != "Available" {
		t.Fatalf("unexpected EIP info: %+v", info)
	}
}

func TestAssociateAndUnassociateEipRequests(t *testing.T) {
	client := &fakeEipClient{}
	ctx := context.Background()

	if err := AssociateEip(ctx, client, "cn-shenzhen", "eip-test", "i-test"); err != nil {
		t.Fatal(err)
	}
	if got := tea.StringValue(client.associateRequest.AllocationId); got != "eip-test" {
		t.Fatalf("AllocationId = %q", got)
	}
	if got := tea.StringValue(client.associateRequest.InstanceId); got != "i-test" {
		t.Fatalf("InstanceId = %q", got)
	}
	if got := tea.StringValue(client.associateRequest.InstanceType); got != eipInstanceTypeEcs {
		t.Fatalf("InstanceType = %q", got)
	}

	if err := UnassociateEip(ctx, client, "cn-shenzhen", "eip-test", "i-test"); err != nil {
		t.Fatal(err)
	}
	if got := tea.StringValue(client.unassociateRequest.AllocationId); got != "eip-test" {
		t.Fatalf("AllocationId = %q", got)
	}
}

func TestWaitForEipInUse(t *testing.T) {
	client := &fakeEipClient{describeResponses: []*vpc20160428.DescribeEipAddressesResponse{
		eipDescribeResponse("eip-test", "203.0.113.10", "Associating", ""),
		eipDescribeResponse("eip-test", "203.0.113.10", "InUse", "i-test"),
	}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	polls := 0
	info, err := WaitForEipInUse(ctx, client, "cn-shenzhen", "eip-test", "i-test", time.Millisecond, func(*EipInfo) {
		polls++
	})
	if err != nil {
		t.Fatal(err)
	}
	if polls != 2 {
		t.Fatalf("polls = %d, want 2", polls)
	}
	if info.IpAddress != "203.0.113.10" || info.InstanceId != "i-test" {
		t.Fatalf("unexpected EIP info: %+v", info)
	}
}
