package grpc

import (
	"context"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	domainportal "github.com/golgoth31/sreportal/internal/domain/portal"
	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
	scalerv1 "github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1"
	"github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1/sreportalv1connect"
)

// ScalerService implements ScalerServiceHandler.
type ScalerService struct {
	sreportalv1connect.UnimplementedScalerServiceHandler
	reader       domainscaler.Reader
	portalReader domainportal.PortalReader
}

func NewScalerService(reader domainscaler.Reader, portalReader domainportal.PortalReader) *ScalerService {
	return &ScalerService{reader: reader, portalReader: portalReader}
}

func (s *ScalerService) ListScalers(
	ctx context.Context,
	req *scalerv1.ListScalersRequest,
) (*scalerv1.ListScalersResponse, error) {
	if enabled, err := IsFeatureEnabled(ctx, s.portalReader, req.Portal, CheckCloudScaler); err != nil {
		return nil, wrapError(connect.CodeInternal, err)
	} else if !enabled {
		return &scalerv1.ListScalersResponse{}, nil
	}

	views, err := s.reader.List(ctx, req.Portal)
	if err != nil {
		return nil, wrapError(connect.CodeInternal, err)
	}

	scalers := make([]*scalerv1.Scaler, 0, len(views))
	for _, v := range views {
		if !matchesScaler(v, req.Search, req.Kind, req.FailingOnly) {
			continue
		}
		scalers = append(scalers, scalerToProto(v))
	}

	return &scalerv1.ListScalersResponse{Scalers: scalers}, nil
}

func matchesScaler(v domainscaler.View, search, kind string, failingOnly bool) bool {
	if kind != "" && v.Kind != kind {
		return false
	}
	if search != "" && !strings.Contains(strings.ToLower(v.Name), strings.ToLower(search)) {
		return false
	}
	if failingOnly && !scalerHasFailures(v) {
		return false
	}
	return true
}

func scalerHasFailures(v domainscaler.View) bool {
	if len(v.Failed) > 0 {
		return true
	}
	for _, step := range v.Steps {
		if step.FailedCount > 0 || len(step.Failed) > 0 {
			return true
		}
	}
	return false
}

func scalerToProto(v domainscaler.View) *scalerv1.Scaler {
	out := &scalerv1.Scaler{
		Portal:             v.Portal,
		Kind:               v.Kind,
		Name:               v.Name,
		Uid:                v.UID,
		DryRun:             v.DryRun,
		Stale:              v.Stale,
		Approximate:        v.Approximate,
		Generation:         v.Generation,
		ObservedGeneration: v.ObservedGeneration,
		Ready:              v.Ready.Status,
		ReadyReason:        v.Ready.Reason,
		ReadyMessage:       v.Ready.Message,
		PeriodType:         v.PeriodType,
		PeriodName:         v.PeriodName,
		InWindow:           v.InWindow,
		ResourceTypes:      v.ResourceTypes,
		Namespaces:         v.Namespaces,
		ExcludeNamespaces:  v.ExcludeNamespaces,
		ProjectId:          v.ProjectID,
		Region:             v.Region,
		Periods:            periodsToProto(v.Periods),
		Success:            resourcesToProto(v.Success),
		Failed:             resourcesToProto(v.Failed),
		Steps:              stepsToProto(v.Steps),
		SuccessCount:       int32(len(v.Success)),
		FailedCount:        int32(len(v.Failed)),
	}
	if !v.LastTransition.IsZero() {
		out.LastTransition = timestamppb.New(v.LastTransition)
	}
	if !v.NextTransition.IsZero() {
		out.NextTransition = timestamppb.New(v.NextTransition)
	}
	return out
}

func periodsToProto(in []domainscaler.PeriodWindow) []*scalerv1.ScalerPeriod {
	if in == nil {
		return nil
	}
	out := make([]*scalerv1.ScalerPeriod, 0, len(in))
	for _, p := range in {
		out = append(out, &scalerv1.ScalerPeriod{
			Name:        p.Name,
			Type:        p.Type,
			Timezone:    p.Timezone,
			Recurring:   p.Recurring,
			Days:        p.Days,
			Start:       p.Start,
			End:         p.End,
			Once:        p.Once,
			Reverse:     p.Reverse,
			GracePeriod: p.GracePeriod,
			Approximate: p.Approximate,
		})
	}
	return out
}

func resourcesToProto(in []domainscaler.ResourceResult) []*scalerv1.ScalerResource {
	if in == nil {
		return nil
	}
	out := make([]*scalerv1.ScalerResource, 0, len(in))
	for _, r := range in {
		out = append(out, &scalerv1.ScalerResource{
			Kind:      r.Kind,
			Namespace: r.Namespace,
			Name:      r.Name,
			Detail:    r.Detail,
		})
	}
	return out
}

func stepsToProto(in []domainscaler.Step) []*scalerv1.ScalerStep {
	if in == nil {
		return nil
	}
	out := make([]*scalerv1.ScalerStep, 0, len(in))
	for _, s := range in {
		out = append(out, &scalerv1.ScalerStep{
			Name:         s.Name,
			Kind:         s.Kind,
			PeriodType:   s.PeriodType,
			PeriodName:   s.PeriodName,
			Ready:        s.Ready,
			SuccessCount: s.SuccessCount,
			FailedCount:  s.FailedCount,
			Failed:       resourcesToProto(s.Failed),
		})
	}
	return out
}
