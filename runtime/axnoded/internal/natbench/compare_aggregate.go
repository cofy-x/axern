package natbench

import (
	"fmt"
	"time"

	"github.com/cofy-x/axern/network/bpfnet"
)

func BuildCompareReport(iptablesRuns, ebpfRuns []Report) (CompareReport, error) {
	iptables, err := AggregateReports(iptablesRuns)
	if err != nil {
		return CompareReport{}, fmt.Errorf("aggregate iptables reports: %w", err)
	}
	ebpf, err := AggregateReports(ebpfRuns)
	if err != nil {
		return CompareReport{}, fmt.Errorf("aggregate ebpf reports: %w", err)
	}

	report := CompareReport{
		Iptables: iptables,
		EBPF:     ebpf,
		Aggregation: AggregationInfo{
			IptablesRuns: len(iptablesRuns),
			EBPFRuns:     len(ebpfRuns),
			Method:       "median per path metric across repeated runs",
		},
	}

	ebpfPaths := make(map[string]PathBenchmark, len(ebpf.Paths))
	for _, path := range ebpf.Paths {
		ebpfPaths[path.Name] = path
	}
	for _, ipt := range iptables.Paths {
		ebpfPath, ok := ebpfPaths[ipt.Name]
		if !ok {
			return CompareReport{}, fmt.Errorf("missing ebpf path %q in aggregated report", ipt.Name)
		}
		iptablesReliability := summarizePathReliability(iptablesRuns, ipt.Name)
		ebpfReliability := summarizePathReliability(ebpfRuns, ebpfPath.Name)
		report.Comparison = append(report.Comparison, ComparisonPath{
			Name: ipt.Name,
			Iptables: ComparisonDatapath{
				ThroughputRPS:     ipt.Summary.ThroughputRPS,
				P50Ms:             ipt.Summary.Latency.P50Ms,
				P95Ms:             ipt.Summary.Latency.P95Ms,
				P99Ms:             ipt.Summary.Latency.P99Ms,
				HostCPUPercent:    ipt.HostCPUPercent,
				TotalRequests:     iptablesReliability.totalRequests,
				TotalSuccesses:    iptablesReliability.totalSuccesses,
				TotalFailures:     iptablesReliability.totalFailures,
				FailureRate:       iptablesReliability.failureRate(),
				RunsWithFailures:  iptablesReliability.runsWithFailures,
				MaxFailures:       iptablesReliability.maxFailures,
				FirstError:        iptablesReliability.firstError,
				Datapath:          ipt.Datapath,
				Profile:           ipt.Profile,
				ClientAfter:       ipt.ClientAfter,
				ClientPeak:        ipt.ClientPeak,
				ClientDelta:       ipt.ClientDelta,
				ClientPeakDelta:   ipt.ClientPeakDelta,
				ClientSamples:     ipt.ClientSamples,
				KernelBefore:      ipt.KernelBefore,
				KernelAfter:       ipt.KernelAfter,
				KernelDelta:       ipt.KernelDelta,
				SNATMapAfter:      ipt.SNATMapAfter,
				SNATMapDelta:      ipt.SNATMapDelta,
				SNATMapPeak:       ipt.SNATMapPeak,
				SNATMapPeakDelta:  ipt.SNATMapPeakDelta,
				SNATMapSamples:    ipt.SNATMapSamples,
				SNATMapPostGC:     ipt.SNATMapPostGC,
				SNATMapGCReleased: ipt.SNATMapGCReleased,
				SampleCount:       len(iptablesRuns),
			},
			EBPF: ComparisonDatapath{
				ThroughputRPS:     ebpfPath.Summary.ThroughputRPS,
				P50Ms:             ebpfPath.Summary.Latency.P50Ms,
				P95Ms:             ebpfPath.Summary.Latency.P95Ms,
				P99Ms:             ebpfPath.Summary.Latency.P99Ms,
				HostCPUPercent:    ebpfPath.HostCPUPercent,
				TotalRequests:     ebpfReliability.totalRequests,
				TotalSuccesses:    ebpfReliability.totalSuccesses,
				TotalFailures:     ebpfReliability.totalFailures,
				FailureRate:       ebpfReliability.failureRate(),
				RunsWithFailures:  ebpfReliability.runsWithFailures,
				MaxFailures:       ebpfReliability.maxFailures,
				FirstError:        ebpfReliability.firstError,
				Datapath:          ebpfPath.Datapath,
				Mode:              ebpfPath.Mode,
				Profile:           ebpfPath.Profile,
				ClientAfter:       ebpfPath.ClientAfter,
				ClientPeak:        ebpfPath.ClientPeak,
				ClientDelta:       ebpfPath.ClientDelta,
				ClientPeakDelta:   ebpfPath.ClientPeakDelta,
				ClientSamples:     ebpfPath.ClientSamples,
				KernelBefore:      ebpfPath.KernelBefore,
				KernelAfter:       ebpfPath.KernelAfter,
				KernelDelta:       ebpfPath.KernelDelta,
				SNATMapAfter:      ebpfPath.SNATMapAfter,
				SNATMapDelta:      ebpfPath.SNATMapDelta,
				SNATMapPeak:       ebpfPath.SNATMapPeak,
				SNATMapPeakDelta:  ebpfPath.SNATMapPeakDelta,
				SNATMapSamples:    ebpfPath.SNATMapSamples,
				SNATMapPostGC:     ebpfPath.SNATMapPostGC,
				SNATMapGCReleased: ebpfPath.SNATMapGCReleased,
				SampleCount:       len(ebpfRuns),
			},
			Delta: ComparisonDelta{
				ThroughputPct: percentDelta(ipt.Summary.ThroughputRPS, ebpfPath.Summary.ThroughputRPS),
				P95Pct:        percentDelta(ipt.Summary.Latency.P95Ms, ebpfPath.Summary.Latency.P95Ms),
				HostCPUPct:    percentDelta(ipt.HostCPUPercent, ebpfPath.HostCPUPercent),
			},
		})
	}
	return report, nil
}

type pathReliability struct {
	totalRequests    int
	totalSuccesses   int
	totalFailures    int
	runsWithFailures int
	maxFailures      int
	firstError       string
}

func (r pathReliability) failureRate() float64 {
	total := r.totalSuccesses + r.totalFailures
	if total == 0 {
		return 0
	}
	return float64(r.totalFailures) / float64(total)
}

func summarizePathReliability(reports []Report, pathName string) pathReliability {
	var out pathReliability
	for _, report := range reports {
		path, ok := findPath(report.Paths, pathName)
		if !ok {
			continue
		}
		summary := path.Summary
		out.totalRequests += summary.Requests
		out.totalSuccesses += summary.Successes
		out.totalFailures += summary.Failures
		if summary.Failures > 0 {
			out.runsWithFailures++
			if summary.Failures > out.maxFailures {
				out.maxFailures = summary.Failures
			}
			if out.firstError == "" {
				out.firstError = summary.FirstError
			}
		}
	}
	return out
}

func AggregateReports(reports []Report) (Report, error) {
	if len(reports) == 0 {
		return Report{}, fmt.Errorf("no reports provided")
	}
	if len(reports) == 1 {
		return reports[0], nil
	}

	base := reports[0]
	aggregated := Report{
		Runtime:     base.Runtime,
		NATBackend:  base.NATBackend,
		StartedAt:   earliestStartedAt(reports),
		CompletedAt: latestCompletedAt(reports),
		Startup:     aggregateStartupSummaries(sampleValues(reports, func(report Report) *StartupSummary { return report.Startup })),
	}

	for _, basePath := range base.Paths {
		samples := make([]PathBenchmark, 0, len(reports))
		for _, report := range reports {
			path, ok := findPath(report.Paths, basePath.Name)
			if !ok {
				return Report{}, fmt.Errorf("missing path %q in report %s/%s", basePath.Name, report.Runtime, report.NATBackend)
			}
			samples = append(samples, path)
		}
		aggregated.Paths = append(aggregated.Paths, aggregatePathSamples(samples))
	}
	return aggregated, nil
}

func aggregatePathSamples(samples []PathBenchmark) PathBenchmark {
	base := samples[0]
	out := base
	out.Datapath = mostCommonString(sampleValues(samples, func(sample PathBenchmark) string { return sample.Datapath }))
	out.Mode = mostCommonString(sampleValues(samples, func(sample PathBenchmark) string { return sample.Mode }))
	out.HostCPUPercent = medianField(samples, func(sample PathBenchmark) float64 { return sample.HostCPUPercent })
	out.ObservedAt = latestObservedAt(samples)
	out.Summary = aggregateWorkloadSummaries(sampleValues(samples, func(sample PathBenchmark) WorkloadSummary { return sample.Summary }))
	out.Profile = aggregateNATProfile(sampleValues(samples, func(sample PathBenchmark) NATProfile { return sample.Profile }))
	out.ClientBefore = aggregateClientResourceSnapshots(sampleValues(samples, func(sample PathBenchmark) ClientResourceSnapshot { return sample.ClientBefore }))
	out.ClientAfter = aggregateClientResourceSnapshots(sampleValues(samples, func(sample PathBenchmark) ClientResourceSnapshot { return sample.ClientAfter }))
	out.ClientPeak = aggregateClientResourceSnapshots(sampleValues(samples, func(sample PathBenchmark) ClientResourceSnapshot { return sample.ClientPeak }))
	out.ClientDelta = aggregateClientResourceDeltas(sampleValues(samples, func(sample PathBenchmark) ClientResourceDelta { return sample.ClientDelta }))
	out.ClientPeakDelta = aggregateClientResourceDeltas(sampleValues(samples, func(sample PathBenchmark) ClientResourceDelta { return sample.ClientPeakDelta }))
	out.ClientSamples = medianField(samples, func(sample PathBenchmark) uint64 { return sample.ClientSamples })
	out.KernelBefore = aggregateKernelStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.KernelStats { return sample.KernelBefore }))
	out.KernelAfter = aggregateKernelStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.KernelStats { return sample.KernelAfter }))
	out.KernelDelta = aggregateKernelStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.KernelStats { return sample.KernelDelta }))
	out.SNATMapBefore = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapBefore }))
	out.SNATMapAfter = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapAfter }))
	out.SNATMapDelta = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapDelta }))
	out.SNATMapPeak = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapPeak }))
	out.SNATMapPeakDelta = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapPeakDelta }))
	out.SNATMapSamples = medianField(samples, func(sample PathBenchmark) uint64 { return sample.SNATMapSamples })
	out.SNATMapPostGC = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapPostGC }))
	out.SNATMapGCReleased = aggregateSNATMapStats(sampleValues(samples, func(sample PathBenchmark) bpfnet.SNATMapStats { return sample.SNATMapGCReleased }))
	out.Attachment = aggregateAttachment(sampleValues(samples, func(sample PathBenchmark) bpfnet.AttachmentReadiness { return sample.Attachment }))
	if len(samples) > 1 {
		out.Notes = appendUniqueStrings(out.Notes, fmt.Sprintf("aggregated across %d runs using median per path metric", len(samples)))
	}
	return out
}

func aggregateWorkloadSummaries(samples []WorkloadSummary) WorkloadSummary {
	base := samples[0]
	failures := int(medianField(samples, func(sample WorkloadSummary) uint64 { return uint64(sample.Failures) }))
	firstError := ""
	if failures > 0 {
		firstError = firstNonEmpty(sampleValues(samples, func(sample WorkloadSummary) string { return sample.FirstError }))
	}
	return WorkloadSummary{
		Requests:        base.Requests,
		Concurrency:     base.Concurrency,
		Successes:       int(medianField(samples, func(sample WorkloadSummary) uint64 { return uint64(sample.Successes) })),
		Failures:        failures,
		FirstError:      firstError,
		DurationSeconds: medianField(samples, func(sample WorkloadSummary) float64 { return sample.DurationSeconds }),
		ThroughputRPS:   medianField(samples, func(sample WorkloadSummary) float64 { return sample.ThroughputRPS }),
		Latency: LatencySummary{
			P50Ms: medianField(samples, func(sample WorkloadSummary) float64 { return sample.Latency.P50Ms }),
			P95Ms: medianField(samples, func(sample WorkloadSummary) float64 { return sample.Latency.P95Ms }),
			P99Ms: medianField(samples, func(sample WorkloadSummary) float64 { return sample.Latency.P99Ms }),
		},
	}
}

func aggregateKernelStats(samples []bpfnet.KernelStats) bpfnet.KernelStats {
	return bpfnet.KernelStats{
		AttachSuccesses:                    medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.AttachSuccesses }),
		SNATHits:                           medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATHits }),
		SNATRevHits:                        medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATRevHits }),
		SNATFwdHits:                        medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATFwdHits }),
		SNATUDPSamePortHits:                medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATUDPSamePortHits }),
		SNATUDPPortRewriteHits:             medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATUDPPortRewriteHits }),
		SNATUDPChecksumHits:                medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATUDPChecksumHits }),
		SNATMappingsProgrammed:             medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATMappingsProgrammed }),
		SNATAllocCollisions:                medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATAllocCollisions }),
		SNATFallbackHits:                   medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATFallbackHits }),
		SNATAllocExhausted:                 medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATAllocExhausted }),
		SNATTCPNonSynMisses:                medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMisses }),
		SNATTCPNonSynMissFINs:              medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMissFINs }),
		SNATTCPNonSynMissRSTs:              medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMissRSTs }),
		SNATTCPNonSynMissACKs:              medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMissACKs }),
		SNATTCPNonSynMissOther:             medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMissOther }),
		SNATFullCloseReclaims:              medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATFullCloseReclaims }),
		SNATFullCloseMarks:                 medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATFullCloseMarks }),
		SNATTCPFullCloseDeletes:            medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPFullCloseDeletes }),
		SNATTCPFullCloseDeletesFwd:         medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPFullCloseDeletesFwd }),
		SNATTCPFullCloseDeletesRev:         medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPFullCloseDeletesRev }),
		SNATTCPNonSynMissFwdLookups:        medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMissFwdLookups }),
		SNATTCPNonSynMissFwdHostMismatches: medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPNonSynMissFwdHostMismatches }),
		SNATTCPReverseMisses:               medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPReverseMisses }),
		SNATTCPReverseMissSynACKs:          medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPReverseMissSynACKs }),
		SNATTCPReverseMissFINs:             medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPReverseMissFINs }),
		SNATTCPReverseMissRSTs:             medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPReverseMissRSTs }),
		SNATTCPReverseMissACKs:             medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPReverseMissACKs }),
		SNATTCPReverseMissOther:            medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.SNATTCPReverseMissOther }),
		NativeRouteSkips:                   medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.NativeRouteSkips }),
		AttachErrors:                       medianField(samples, func(sample bpfnet.KernelStats) uint64 { return sample.AttachErrors }),
	}
}

func aggregateSNATMapStats(samples []bpfnet.SNATMapStats) bpfnet.SNATMapStats {
	return bpfnet.SNATMapStats{
		FwdEntries:             medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdEntries }),
		FwdTCPEntries:          medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdTCPEntries }),
		FwdUDPEntries:          medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdUDPEntries }),
		FwdICMPEntries:         medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdICMPEntries }),
		FwdActiveEntries:       medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdActiveEntries }),
		FwdClosingEntries:      medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdClosingEntries }),
		FwdOrigClosingEntries:  medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdOrigClosingEntries }),
		FwdReplyClosingEntries: medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdReplyClosingEntries }),
		FwdFullClosingEntries:  medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.FwdFullClosingEntries }),
		RevEntries:             medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevEntries }),
		RevTCPEntries:          medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevTCPEntries }),
		RevUDPEntries:          medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevUDPEntries }),
		RevICMPEntries:         medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevICMPEntries }),
		RevActiveEntries:       medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevActiveEntries }),
		RevClosingEntries:      medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevClosingEntries }),
		RevOrigClosingEntries:  medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevOrigClosingEntries }),
		RevReplyClosingEntries: medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevReplyClosingEntries }),
		RevFullClosingEntries:  medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevFullClosingEntries }),
		RevReverseEntries:      medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevReverseEntries }),
		RevAliasEntries:        medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.RevAliasEntries }),
		TranslatedPortsUsed:    medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.TranslatedPortsUsed }),
		UDPTranslatedPortsUsed: medianField(samples, func(sample bpfnet.SNATMapStats) uint64 { return sample.UDPTranslatedPortsUsed }),
	}
}

func aggregateNATProfile(samples []NATProfile) NATProfile {
	return NATProfile{
		SNATMappingsPerSuccess:  medianField(samples, func(sample NATProfile) float64 { return sample.SNATMappingsPerSuccess }),
		SNATForwardReuseRatio:   medianField(samples, func(sample NATProfile) float64 { return sample.SNATForwardReuseRatio }),
		SNATReverseHitRatio:     medianField(samples, func(sample NATProfile) float64 { return sample.SNATReverseHitRatio }),
		SNATFallbackRatio:       medianField(samples, func(sample NATProfile) float64 { return sample.SNATFallbackRatio }),
		SNATAllocExhaustedRatio: medianField(samples, func(sample NATProfile) float64 { return sample.SNATAllocExhaustedRatio }),
		SNATTCPNonSynMissRatio:  medianField(samples, func(sample NATProfile) float64 { return sample.SNATTCPNonSynMissRatio }),
		SNATUDPSamePortRatio:    medianField(samples, func(sample NATProfile) float64 { return sample.SNATUDPSamePortRatio }),
		SNATUDPPortRewriteRatio: medianField(samples, func(sample NATProfile) float64 { return sample.SNATUDPPortRewriteRatio }),
		SNATUDPChecksumRatio:    medianField(samples, func(sample NATProfile) float64 { return sample.SNATUDPChecksumRatio }),
	}
}

func aggregateAttachment(samples []bpfnet.AttachmentReadiness) bpfnet.AttachmentReadiness {
	var devices []string
	for _, sample := range samples {
		devices = append(devices, sample.UplinkDevices...)
	}
	return bpfnet.AttachmentReadiness{
		UplinkDevices:       appendUniqueStrings(nil, devices...),
		IngressTCAttached:   allTrue(sampleValues(samples, func(sample bpfnet.AttachmentReadiness) bool { return sample.IngressTCAttached })),
		EgressTCAttached:    allTrue(sampleValues(samples, func(sample bpfnet.AttachmentReadiness) bool { return sample.EgressTCAttached })),
		PinnedMapsReady:     allTrue(sampleValues(samples, func(sample bpfnet.AttachmentReadiness) bool { return sample.PinnedMapsReady })),
		PinnedProgramsReady: allTrue(sampleValues(samples, func(sample bpfnet.AttachmentReadiness) bool { return sample.PinnedProgramsReady })),
	}
}

func aggregateStartupSummaries(summaries []*StartupSummary) *StartupSummary {
	var base *StartupSummary
	for _, summary := range summaries {
		if summary != nil {
			base = summary
			break
		}
	}
	if base == nil {
		return nil
	}

	out := &StartupSummary{
		Runtime:    base.Runtime,
		RootfsType: base.RootfsType,
		Classes:    map[string]StartupClassSummary{},
		Phases:     map[string]StartupPhaseSummary{},
	}

	classDurationWeight := make(map[string]float64)
	bundleMaterializeWeight := 0.0
	bundleMaterializeCount := uint64(0)
	for _, summary := range summaries {
		if summary == nil {
			continue
		}
		for startClass, classSummary := range summary.Classes {
			aggregated := out.Classes[startClass]
			aggregated.OKCount += classSummary.OKCount
			aggregated.ErrorCount += classSummary.ErrorCount
			aggregated.Histogram = mergeHistogram(aggregated.Histogram, classSummary.Histogram)
			classDurationWeight[startClass] += classSummary.AverageDurationSeconds * float64(classSummary.OKCount)
			out.Classes[startClass] = aggregated
		}
		for phase, phaseSummary := range summary.Phases {
			aggregatedPhase := out.Phases[phase]
			if aggregatedPhase.Classes == nil {
				aggregatedPhase.Classes = map[string]StartupPhaseClassSummary{}
			}
			for startClass, classSummary := range phaseSummary.Classes {
				aggregatedClass := aggregatedPhase.Classes[startClass]
				aggregatedClass.Count += classSummary.Count
				aggregatedClass.ErrorCount += classSummary.ErrorCount
				aggregatedClass.Histogram = mergeHistogram(aggregatedClass.Histogram, classSummary.Histogram)
				aggregatedClass.AverageDurationSeconds += classSummary.AverageDurationSeconds * float64(classSummary.Count)
				aggregatedPhase.Classes[startClass] = aggregatedClass
			}
			out.Phases[phase] = aggregatedPhase
		}
		if summary.Bundle != nil {
			if out.Bundle == nil {
				out.Bundle = &BundleTemplateSummary{}
			}
			out.Bundle.HitCount += summary.Bundle.HitCount
			out.Bundle.MissCount += summary.Bundle.MissCount
			out.Bundle.ErrorCount += summary.Bundle.ErrorCount
			out.Bundle.MaterializeHistogram = mergeHistogram(out.Bundle.MaterializeHistogram, summary.Bundle.MaterializeHistogram)
			count := summary.Bundle.HitCount + summary.Bundle.MissCount
			bundleMaterializeWeight += summary.Bundle.AverageMaterializeDurationSec * float64(count)
			bundleMaterializeCount += count
		}
	}

	for startClass, aggregated := range out.Classes {
		if aggregated.Histogram != nil && aggregated.Histogram.Count > 0 {
			aggregated.AverageDurationSeconds = aggregated.Histogram.SumSeconds / float64(aggregated.Histogram.Count)
			aggregated.Quantiles = histogramQuantiles(aggregated.Histogram)
		} else if aggregated.OKCount > 0 {
			aggregated.AverageDurationSeconds = classDurationWeight[startClass] / float64(aggregated.OKCount)
		}
		out.Classes[startClass] = aggregated
	}
	if len(out.Classes) == 0 {
		out.Classes = nil
	}

	for phase, aggregatedPhase := range out.Phases {
		for startClass, aggregatedClass := range aggregatedPhase.Classes {
			if aggregatedClass.Histogram != nil && aggregatedClass.Histogram.Count > 0 {
				aggregatedClass.AverageDurationSeconds = aggregatedClass.Histogram.SumSeconds / float64(aggregatedClass.Histogram.Count)
				aggregatedClass.Quantiles = histogramQuantiles(aggregatedClass.Histogram)
			} else if aggregatedClass.Count > 0 {
				aggregatedClass.AverageDurationSeconds = aggregatedClass.AverageDurationSeconds / float64(aggregatedClass.Count)
			}
			aggregatedPhase.Classes[startClass] = aggregatedClass
		}
		out.Phases[phase] = aggregatedPhase
	}
	if len(out.Phases) == 0 {
		out.Phases = nil
	}
	if out.Bundle != nil {
		if out.Bundle.MaterializeHistogram != nil && out.Bundle.MaterializeHistogram.Count > 0 {
			out.Bundle.AverageMaterializeDurationSec = out.Bundle.MaterializeHistogram.SumSeconds / float64(out.Bundle.MaterializeHistogram.Count)
			out.Bundle.MaterializeQuantiles = histogramQuantiles(out.Bundle.MaterializeHistogram)
		} else if bundleMaterializeCount > 0 {
			out.Bundle.AverageMaterializeDurationSec = bundleMaterializeWeight / float64(bundleMaterializeCount)
		}
		if out.Bundle.HitCount == 0 && out.Bundle.MissCount == 0 && out.Bundle.ErrorCount == 0 && out.Bundle.AverageMaterializeDurationSec == 0 {
			out.Bundle = nil
		}
	}
	finalizeStartupSummary(out)

	return out
}

func findPath(paths []PathBenchmark, name string) (PathBenchmark, bool) {
	for _, path := range paths {
		if path.Name == name {
			return path, true
		}
	}
	return PathBenchmark{}, false
}

func earliestStartedAt(reports []Report) time.Time {
	earliest := reports[0].StartedAt
	for _, report := range reports[1:] {
		if report.StartedAt.Before(earliest) {
			earliest = report.StartedAt
		}
	}
	return earliest
}

func latestCompletedAt(reports []Report) time.Time {
	latest := reports[0].CompletedAt
	for _, report := range reports[1:] {
		if report.CompletedAt.After(latest) {
			latest = report.CompletedAt
		}
	}
	return latest
}

func latestObservedAt(samples []PathBenchmark) time.Time {
	latest := samples[0].ObservedAt
	for _, sample := range samples[1:] {
		if sample.ObservedAt.After(latest) {
			latest = sample.ObservedAt
		}
	}
	return latest
}
