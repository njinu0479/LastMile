// sysinfo — 관리자 전용 호스트(또는 컨테이너) 리소스 스냅샷
//
// Docker 안에서 보면 대개 해당 컨테이너의 cgroup 한도·사용량에 가깝고,
// 호스트 전체가 아닐 수 있습니다.

package sysinfo

import (
	"net/http"
	"runtime"
	"time"

	"last_mile_backend/core"

	"github.com/gin-gonic/gin"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"
)

// SystemStatsResponse : GET .../admin/system/stats (및 호환용 .../internal/system/stats) JSON
type SystemStatsResponse struct {
	CollectedAt string `json:"collected_at"`

	Hostname      string  `json:"hostname"`
	UptimeSeconds uint64  `json:"uptime_seconds"`
	OS            string  `json:"os"`
	Platform      string  `json:"platform"`
	KernelVersion string  `json:"kernel_version,omitempty"`

	CPUPercentAvg     float64   `json:"cpu_percent_avg"`
	CPUPercentPerCore []float64 `json:"cpu_percent_per_core,omitempty"`

	MemTotalBytes   uint64  `json:"mem_total_bytes"`
	MemUsedBytes    uint64  `json:"mem_used_bytes"`
	MemUsedPercent  float64 `json:"mem_used_percent"`
	SwapTotalBytes  uint64  `json:"swap_total_bytes"`
	SwapUsedBytes   uint64  `json:"swap_used_bytes"`
	SwapUsedPercent float64 `json:"swap_used_percent"`

	DiskPath        string  `json:"disk_path"`
	DiskTotalBytes  uint64  `json:"disk_total_bytes"`
	DiskUsedBytes   uint64  `json:"disk_used_bytes"`
	DiskUsedPercent float64 `json:"disk_used_percent"`

	GoAllocBytes uint64 `json:"go_alloc_bytes"`
	GoSysBytes   uint64 `json:"go_sys_bytes"`
	GoNumGoroutine int  `json:"go_num_goroutine"`

	Warnings []string `json:"warnings,omitempty"`
}

// RegisterRoutes : /api/v1/system/* (권장, 일부 WAF가 /admin/ 을 404로 막는 경우 대비)
// + /api/v1/admin/system/* + /api/v1/internal/system/* (호환)
func RegisterRoutes(r *gin.RouterGroup, jm *core.JWTManager) {
	authAdmin := []gin.HandlerFunc{core.AuthMiddleware(jm), core.AdminMiddleware()}

	sys := r.Group("/system")
	sys.Use(authAdmin...)
	sys.GET("/stats", getSystemStats)

	legacyAdmin := r.Group("/admin/system")
	legacyAdmin.Use(authAdmin...)
	legacyAdmin.GET("/stats", getSystemStats)

	legacyInternal := r.Group("/internal/system")
	legacyInternal.Use(authAdmin...)
	legacyInternal.GET("/stats", getSystemStats)
}

func getSystemStats(ctx *gin.Context) {
	out := SystemStatsResponse{
		CollectedAt: time.Now().UTC().Format(time.RFC3339),
		Warnings:    nil,
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	out.GoAllocBytes = ms.Alloc
	out.GoSysBytes = ms.Sys
	out.GoNumGoroutine = runtime.NumGoroutine()

	if hi, err := host.Info(); err != nil {
		out.Warnings = append(out.Warnings, "host: "+err.Error())
	} else {
		out.Hostname = hi.Hostname
		out.UptimeSeconds = hi.Uptime
		out.OS = hi.OS
		out.Platform = hi.Platform
		out.KernelVersion = hi.KernelVersion
	}

	// 짧은 샘플링(관리자 페이지용). 첫 호출은 ~250ms 정도 걸릴 수 있음.
	const sample = 250 * time.Millisecond
	if per, err := cpu.Percent(sample, true); err != nil {
		out.Warnings = append(out.Warnings, "cpu: "+err.Error())
	} else {
		out.CPUPercentPerCore = per
		var sum float64
		for _, p := range per {
			sum += p
		}
		if len(per) > 0 {
			out.CPUPercentAvg = sum / float64(len(per))
		}
	}

	if vm, err := mem.VirtualMemory(); err != nil {
		out.Warnings = append(out.Warnings, "mem: "+err.Error())
	} else {
		out.MemTotalBytes = vm.Total
		out.MemUsedBytes = vm.Used
		out.MemUsedPercent = vm.UsedPercent
	}
	if sm, err := mem.SwapMemory(); err != nil {
		out.Warnings = append(out.Warnings, "swap: "+err.Error())
	} else {
		out.SwapTotalBytes = sm.Total
		out.SwapUsedBytes = sm.Used
		out.SwapUsedPercent = sm.UsedPercent
	}

	const diskPath = "/"
	if du, err := disk.Usage(diskPath); err != nil {
		out.Warnings = append(out.Warnings, "disk: "+err.Error())
	} else {
		out.DiskPath = diskPath
		out.DiskTotalBytes = du.Total
		out.DiskUsedBytes = du.Used
		out.DiskUsedPercent = du.UsedPercent
	}

	ctx.JSON(http.StatusOK, out)
}
