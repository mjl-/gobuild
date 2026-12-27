package main

import (
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

func registerGobuildMetrics() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewBuildInfoCollector(),
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		metricPanics,
		metricGoproxyResolveVersionDuration,
		metricGoproxyListDuration,
		metricGoproxyListErrors,
		metricHTTPRequestsServerErrors,
		metricHTTPRequestsUserErrors,
		metricClientBuildRequests,
		metricClientBuildRequestsBad,
		metricClientBuildRequestsLimitedRecent,
		metricClientBuildRequestsLimitedOld,
		metricPageDuration,
		metricGogetDuration,
		metricGogetErrors,
		metricListPackageErrors,
		metricNotMainErrors,
		metricResolveVersionErrors,
		metricCompileDuration,
		metricCompileOSErrors,
		metricCompileArchErrors,
		metricCompileVersionErrors,
		metricBuildTotal,
		metricBuildErrors,
		metricBuildErrorsUnknownReason,
		metricRecompile,
		metricRecompileMismatch,
		metricVerifyDuration,
		metricVerifyErrors,
		metricVerifyMismatch,
		metricTlogAddErrors,
		metricTlogConsistencyErrors,
		metricTlogRecords,
		metricCommandsBusy,
		metricTlogOpsSignedErrors,
		metricTlogOpsReadrecordsErrors,
		metricTlogOpsLookupErrors,
		metricTlogOpsReadtiledataErrors,
		metricTlogOpsSignedDuration,
		metricTlogOpsReadrecordsDuration,
		metricTlogOpsLookupDuration,
		metricTlogOpsReadtiledataDuration,
	)
	return reg
}

var (
	metricPanics = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_panics_total",
			Help: "Number of unhandled panics.",
		},
	)
	metricGoproxyResolveVersionDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gobuild_goproxy_resolve_version_duration_seconds",
			Help:    "Duration of request to goproxy to resolve module version in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64, 128},
		},
	)

	metricGoproxyListDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gobuild_goproxy_list_duration_seconds",
			Help:    "Duration of request to goproxy to list module versions in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64, 128},
		},
	)
	metricGoproxyListErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_goproxy_list_errors_total",
			Help: "Number of error reponses from goproxy for listing module versions, per http response code.",
		},
		[]string{"code"},
	)

	metricHTTPRequestsServerErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_http_requests_server_errors_total",
			Help: "Total number of http requests resulting in a 5xx response.",
		},
	)
	metricHTTPRequestsUserErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_http_requests_user_errors_total",
			Help: "Total number of http requests resulting in a 4xx response.",
		},
	)

	metricClientBuildRequests = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_client_build_requests_total",
			Help: "Total number of build requests from clients.",
		},
	)
	metricClientBuildRequestsBad = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_client_build_requests_bad_total",
			Help: "Total number of build requests from bad clients that were blocked.",
		},
	)
	metricClientBuildRequestsLimitedRecent = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_client_build_requests_limited_recent_total",
			Help: "Total number of rejected build requests due to the rate limit for builds with recent go versions.",
		},
	)
	metricClientBuildRequestsLimitedOld = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_client_build_requests_limited_old_total",
			Help: "Total number of rejected build requests due to the rate limit for builds with old go versions.",
		},
	)

	metricPageDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gobuild_page_duration_seconds",
			Help:    "Duration of request for page in seconds, per http response code.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64, 128},
		},
		[]string{"page"},
	)

	metricGogetDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gobuild_goget_duration_seconds",
			Help:    "Duration of go get to fetch module source in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64, 128},
		},
	)
	metricGogetErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_goget_errors_total",
			Help: "Number of error reponses during go get.",
		},
	)
	metricListPackageErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_list_package_errors_total",
			Help: "Number of errors listing packages.",
		},
	)
	metricNotMainErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_not_main_errors_total",
			Help: "Number of errors due to requested package not being main.",
		},
	)
	metricResolveVersionErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_resolve_version_errors_total",
			Help: "Number of errors while resolving version for module.",
		},
	)

	metricCompileDuration = prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "gobuild_compile_duration_seconds",
			Help:    "Duration of go build to compile program in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64, 128, 256},
		},
	)
	metricCompileOSErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_compile_goos_errors_total",
			Help: "Number of error reponses during go build per goos.",
		},
		[]string{"goos"},
	)
	metricCompileArchErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_compile_goarch_errors_total",
			Help: "Number of error reponses during go build per goarch.",
		},
		[]string{"goarch"},
	)
	metricCompileVersionErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_compile_goversion_errors_total",
			Help: "Number of error reponses during go build per goversion.",
		},
		[]string{"goversion"},
	)

	metricBuildTotal = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_build_total",
			Help: "Total number of builds.",
		},
	)
	metricBuildErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_build_errors_total",
			Help: "Total number of failed builds, including those where the code can never be compiled, e.g. due to invalid source or use of wrong toolchain version.",
		},
	)
	metricBuildErrorsUnknownReason = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_build_errors_unknown_reason_total",
			Help: "Total number of failed builds with unknown reason, not due to bad code or use of wrong toolchain version.",
		},
	)

	metricRecompile = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_recompile_total",
			Help: "Number of times we recompiled a binary (after it was cleaned up and requested again).",
		},
	)
	metricRecompileMismatch = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_recompile_mismatch_total",
			Help: "Number of sum mismatches when recompiling cleaned up binaries.",
		},
		[]string{"goos", "goarch", "goversion"},
	)

	metricVerifyDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "gobuild_verify_duration_seconds",
			Help:    "Duration of verifying build with other backend, in seconds.",
			Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64, 128, 256},
		},
		[]string{"baseurl"},
	)
	metricVerifyErrors = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_verify_errors_total",
			Help: "Number of error reponses verifying with other backends.",
		},
		[]string{"baseurl"},
	)
	metricVerifyMismatch = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "gobuild_verify_mismatch_total",
			Help: "Number of sum mismatches with other backends.",
		},
		[]string{"baseurl", "goos", "goarch", "goversion"},
	)

	metricTlogAddErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_tlog_add_errors_total",
			Help: "Number of errors (of any kind, including consistency) while adding a sum to the transparency log.",
		},
	)
	metricTlogConsistencyErrors = prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: "gobuild_tlog_consistency_errors_total",
			Help: "Number of consistency errors encountered while adding a sum to the transparency log.",
		},
	)
	metricTlogRecords = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "gobuild_tlog_record_total",
			Help: "Number of records in the transparency log.",
		},
	)
	metricCommandsBusy = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "gobuild_commands_busy_total",
			Help: "Number of commands that are busy (acquired).",
		},
	)

	metricTlogOpsSignedErrors       = newOpsErrorCounter("signed")
	metricTlogOpsReadrecordsErrors  = newOpsErrorCounter("readrecords")
	metricTlogOpsLookupErrors       = newOpsErrorCounter("lookup")
	metricTlogOpsReadtiledataErrors = newOpsErrorCounter("readtiledata")

	metricTlogOpsSignedDuration       = newOpsHistogram("signed")
	metricTlogOpsReadrecordsDuration  = newOpsHistogram("readrecords")
	metricTlogOpsLookupDuration       = newOpsHistogram("lookup")
	metricTlogOpsReadtiledataDuration = newOpsHistogram("readtiledata")
)

func newOpsErrorCounter(op string) prometheus.Counter {
	return prometheus.NewCounter(
		prometheus.CounterOpts{
			Name: fmt.Sprintf("gobuild_tlog_ops_%s_errors_total", op),
			Help: fmt.Sprintf("Number of transparency log errors for server op %s on the transparency log.", op),
		},
	)
}

func newOpsHistogram(op string) prometheus.Histogram {
	return prometheus.NewHistogram(
		prometheus.HistogramOpts{
			Name:    fmt.Sprintf("gobuild_tlog_ops_%s_duration_seconds", op),
			Help:    fmt.Sprintf("Duration of transparency log server op %s in seconds.", op),
			Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.25, 0.5, 1},
		},
	)
}

func observePage(page string, t0 time.Time) {
	metricPageDuration.WithLabelValues(page).Observe(time.Since(t0).Seconds())
}
