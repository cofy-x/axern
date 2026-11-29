package natbench

import "time"

func aggregateClientResourceSnapshots(samples []ClientResourceSnapshot) ClientResourceSnapshot {
	if len(samples) == 0 {
		return ClientResourceSnapshot{}
	}

	var errors []string
	for _, sample := range samples {
		errors = append(errors, sample.CollectionErrors...)
	}

	return ClientResourceSnapshot{
		CollectedAt:          latestClientResourceCollectedAt(samples),
		OpenFileLimit:        medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.OpenFileLimit }),
		EphemeralPortFirst:   medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.EphemeralPortFirst }),
		EphemeralPortLast:    medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.EphemeralPortLast }),
		EphemeralPortCount:   medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.EphemeralPortCount }),
		TCPTimeWaitReuse:     medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.TCPTimeWaitReuse }),
		TCPFinTimeoutSeconds: medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.TCPFinTimeoutSeconds }),
		TCPTimeWaitCount:     medianField(samples, func(sample ClientResourceSnapshot) uint64 { return sample.TCPTimeWaitCount }),
		TCPTimeWaitSource:    mostCommonString(sampleValues(samples, func(sample ClientResourceSnapshot) string { return sample.TCPTimeWaitSource })),
		Sockstat:             aggregateSocketStats(sampleValues(samples, func(sample ClientResourceSnapshot) SocketStats { return sample.Sockstat })),
		TCPTable:             aggregateTCPTableStats(sampleValues(samples, func(sample ClientResourceSnapshot) TCPTableStats { return sample.TCPTable })),
		CollectionErrors:     appendUniqueStrings(nil, errors...),
	}
}

func aggregateClientResourceDeltas(samples []ClientResourceDelta) ClientResourceDelta {
	if len(samples) == 0 {
		return ClientResourceDelta{}
	}
	return ClientResourceDelta{
		SocketsUsed: medianField(samples, func(sample ClientResourceDelta) int64 { return sample.SocketsUsed }),
		TCPInUse:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPInUse }),
		TCPOrphan:   medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPOrphan }),
		TCPTimeWait: medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTimeWait }),
		TCPAlloc:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPAlloc }),
		TCPMem:      medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPMem }),
		UDPInUse:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.UDPInUse }),
		UDPMem:      medianField(samples, func(sample ClientResourceDelta) int64 { return sample.UDPMem }),
		RAWInUse:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.RAWInUse }),
		FRAGInUse:   medianField(samples, func(sample ClientResourceDelta) int64 { return sample.FRAGInUse }),
		FRAGMemory:  medianField(samples, func(sample ClientResourceDelta) int64 { return sample.FRAGMemory }),

		TCPTableEntries:     medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableEntries }),
		TCPTableEstablished: medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableEstablished }),
		TCPTableSynSent:     medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableSynSent }),
		TCPTableSynRecv:     medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableSynRecv }),
		TCPTableFinWait1:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableFinWait1 }),
		TCPTableFinWait2:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableFinWait2 }),
		TCPTableTimeWait:    medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableTimeWait }),
		TCPTableCloseWait:   medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableCloseWait }),
		TCPTableListen:      medianField(samples, func(sample ClientResourceDelta) int64 { return sample.TCPTableListen }),
	}
}

func CombineClientResourceSnapshots(samples []ClientResourceSnapshot) ClientResourceSnapshot {
	if len(samples) == 0 {
		return ClientResourceSnapshot{}
	}
	var out ClientResourceSnapshot
	var errors []string
	for _, sample := range samples {
		if sample.CollectedAt.After(out.CollectedAt) {
			out.CollectedAt = sample.CollectedAt
		}
		out.OpenFileLimit += sample.OpenFileLimit
		out.EphemeralPortFirst = minNonZeroUint64(out.EphemeralPortFirst, sample.EphemeralPortFirst)
		out.EphemeralPortLast = maxUint64(out.EphemeralPortLast, sample.EphemeralPortLast)
		out.EphemeralPortCount += sample.EphemeralPortCount
		out.TCPTimeWaitReuse = maxUint64(out.TCPTimeWaitReuse, sample.TCPTimeWaitReuse)
		out.TCPFinTimeoutSeconds = maxUint64(out.TCPFinTimeoutSeconds, sample.TCPFinTimeoutSeconds)
		out.TCPTimeWaitCount += tcpTimeWaitCount(sample)
		out.Sockstat = addSocketStats(out.Sockstat, sample.Sockstat)
		out.TCPTable = addTCPTableStats(out.TCPTable, sample.TCPTable)
		errors = append(errors, sample.CollectionErrors...)
	}
	if out.TCPTimeWaitCount > 0 {
		out.TCPTimeWaitSource = "combined"
	} else {
		out.TCPTimeWaitSource = mostCommonString(sampleValues(samples, func(sample ClientResourceSnapshot) string { return sample.TCPTimeWaitSource }))
	}
	out.CollectionErrors = appendUniqueStrings(nil, errors...)
	return out
}

func addSocketStats(a, b SocketStats) SocketStats {
	return SocketStats{
		SocketsUsed: a.SocketsUsed + b.SocketsUsed,
		TCPInUse:    a.TCPInUse + b.TCPInUse,
		TCPOrphan:   a.TCPOrphan + b.TCPOrphan,
		TCPTimeWait: a.TCPTimeWait + b.TCPTimeWait,
		TCPAlloc:    a.TCPAlloc + b.TCPAlloc,
		TCPMem:      a.TCPMem + b.TCPMem,
		UDPInUse:    a.UDPInUse + b.UDPInUse,
		UDPMem:      a.UDPMem + b.UDPMem,
		RAWInUse:    a.RAWInUse + b.RAWInUse,
		FRAGInUse:   a.FRAGInUse + b.FRAGInUse,
		FRAGMemory:  a.FRAGMemory + b.FRAGMemory,
	}
}

func addTCPTableStats(a, b TCPTableStats) TCPTableStats {
	return TCPTableStats{
		Entries:     a.Entries + b.Entries,
		Established: a.Established + b.Established,
		SynSent:     a.SynSent + b.SynSent,
		SynRecv:     a.SynRecv + b.SynRecv,
		FinWait1:    a.FinWait1 + b.FinWait1,
		FinWait2:    a.FinWait2 + b.FinWait2,
		TimeWait:    a.TimeWait + b.TimeWait,
		Close:       a.Close + b.Close,
		CloseWait:   a.CloseWait + b.CloseWait,
		LastAck:     a.LastAck + b.LastAck,
		Listen:      a.Listen + b.Listen,
		Closing:     a.Closing + b.Closing,
	}
}

func aggregateSocketStats(samples []SocketStats) SocketStats {
	return SocketStats{
		SocketsUsed: medianField(samples, func(sample SocketStats) uint64 { return sample.SocketsUsed }),
		TCPInUse:    medianField(samples, func(sample SocketStats) uint64 { return sample.TCPInUse }),
		TCPOrphan:   medianField(samples, func(sample SocketStats) uint64 { return sample.TCPOrphan }),
		TCPTimeWait: medianField(samples, func(sample SocketStats) uint64 { return sample.TCPTimeWait }),
		TCPAlloc:    medianField(samples, func(sample SocketStats) uint64 { return sample.TCPAlloc }),
		TCPMem:      medianField(samples, func(sample SocketStats) uint64 { return sample.TCPMem }),
		UDPInUse:    medianField(samples, func(sample SocketStats) uint64 { return sample.UDPInUse }),
		UDPMem:      medianField(samples, func(sample SocketStats) uint64 { return sample.UDPMem }),
		RAWInUse:    medianField(samples, func(sample SocketStats) uint64 { return sample.RAWInUse }),
		FRAGInUse:   medianField(samples, func(sample SocketStats) uint64 { return sample.FRAGInUse }),
		FRAGMemory:  medianField(samples, func(sample SocketStats) uint64 { return sample.FRAGMemory }),
	}
}

func aggregateTCPTableStats(samples []TCPTableStats) TCPTableStats {
	return TCPTableStats{
		Entries:     medianField(samples, func(sample TCPTableStats) uint64 { return sample.Entries }),
		Established: medianField(samples, func(sample TCPTableStats) uint64 { return sample.Established }),
		SynSent:     medianField(samples, func(sample TCPTableStats) uint64 { return sample.SynSent }),
		SynRecv:     medianField(samples, func(sample TCPTableStats) uint64 { return sample.SynRecv }),
		FinWait1:    medianField(samples, func(sample TCPTableStats) uint64 { return sample.FinWait1 }),
		FinWait2:    medianField(samples, func(sample TCPTableStats) uint64 { return sample.FinWait2 }),
		TimeWait:    medianField(samples, func(sample TCPTableStats) uint64 { return sample.TimeWait }),
		Close:       medianField(samples, func(sample TCPTableStats) uint64 { return sample.Close }),
		CloseWait:   medianField(samples, func(sample TCPTableStats) uint64 { return sample.CloseWait }),
		LastAck:     medianField(samples, func(sample TCPTableStats) uint64 { return sample.LastAck }),
		Listen:      medianField(samples, func(sample TCPTableStats) uint64 { return sample.Listen }),
		Closing:     medianField(samples, func(sample TCPTableStats) uint64 { return sample.Closing }),
	}
}

func latestClientResourceCollectedAt(samples []ClientResourceSnapshot) time.Time {
	var latest time.Time
	for _, sample := range samples {
		if sample.CollectedAt.After(latest) {
			latest = sample.CollectedAt
		}
	}
	return latest
}
