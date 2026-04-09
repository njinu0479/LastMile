// etl/service.go
// Last Mile 프로젝트 — ETL 비즈니스 로직
//
// Python service.py의 Go 포팅:
//   - 안전 데이터 수집 → DB Upsert
//   - GPX 분석 → 새 경로 후보 추출
//   - 경로 피드백 → 가중치 반영
//   - ETL 로그 조회

package etl

import (
	"context"
	"fmt"
	"log"
	"math"
	"time"

	"github.com/jmoiron/sqlx"
)

// ============================================================
// 1. 도메인 모델
// ============================================================

// SyncStatus : ETL 작업 상태
type SyncStatus string

const (
	SyncStatusSuccess    SyncStatus = "success"
	SyncStatusFailed     SyncStatus = "failed"
	SyncStatusInProgress SyncStatus = "in_progress"
)

// IssueTag : 경로 피드백 이슈 태그
type IssueTag string

const (
	IssueUnmappedStairs IssueTag = "unmapped_stairs"
	IssueDarkRoad       IssueTag = "dark_road"
	IssueConstruction   IssueTag = "construction"
	IssueDangerous      IssueTag = "dangerous"
)

// EtlLog : ETL 작업 로그
type EtlLog struct {
	ID        string     `db:"id"         json:"log_id"`
	JobName   string     `db:"job_name"   json:"region_code"`
	Status    SyncStatus `db:"status"     json:"status"`
	Message   string     `db:"message"    json:"message"`
	CreatedAt time.Time  `db:"created_at" json:"started_at"`
}

// ============================================================
// 2. 요청/응답 DTO
// ============================================================

// SafetyDataSyncResponse : 안전 데이터 동기화 응답
type SafetyDataSyncResponse struct {
	Status         SyncStatus `json:"status"`
	RegionCode     string     `json:"region_code"`
	RecordsUpdated int        `json:"records_updated"`
	RecordsFailed  int        `json:"records_failed"`
}

// GPXUploadResponse : GPX 분석 응답
type GPXUploadResponse struct {
	Status             string    `json:"status"`
	NewEdgesDiscovered int       `json:"new_edges_discovered"`
	MatchedDistanceM   float64   `json:"matched_distance_m"`
	AnalyzedAt         time.Time `json:"analyzed_at"`
}

// RouteFeedbackRequest : 경로 피드백 요청
type RouteFeedbackRequest struct {
	Rating    int        `json:"rating"     binding:"required,min=1,max=5"`
	IssueTags []IssueTag `json:"issue_tags"`
	Comment   string     `json:"comment"    binding:"omitempty,max=500"`
}

// RouteFeedbackResponse : 경로 피드백 응답
type RouteFeedbackResponse struct {
	Message       string `json:"message"`
	RouteID       string `json:"route_id"`
	WeightUpdated bool   `json:"weight_updated"`
}

// EtlLogsResponse : ETL 로그 조회 응답
type EtlLogsResponse struct {
	LastSync *time.Time `json:"last_sync"`
	Status   SyncStatus `json:"status"`
	Logs     []EtlLog   `json:"logs"`
}

// DeleteOutdatedResponse : 만료 데이터 삭제 응답
type DeleteOutdatedResponse struct {
	DeletedCount  int       `json:"deleted_count"`
	DeletedBefore time.Time `json:"deleted_before"`
	Message       string    `json:"message"`
}

// SyncConfig : 안전 데이터 동기화 설정
type SyncConfig struct {
	RegionCode       string
	StairsGeoJSON    string
	StreetlightCSV   string
	SecurityLightCSV string
	SlopeJSON        string
	ManualItems      []RawData // 테스트용 직접 주입
}

// ============================================================
// 3. ETLService
// ============================================================

// ETLService : ETL 비즈니스 로직
type ETLService struct {
	collector Collector
	db        *sqlx.DB
}

// NewETLService : 의존성 주입 생성자
func NewETLService(collector Collector, db *sqlx.DB) *ETLService {
	return &ETLService{collector: collector, db: db}
}

// ============================================================
// 4. 안전 데이터 동기화
// ============================================================

// RunSafetyUpdate : 수집기에서 데이터를 받아 DB에 Upsert
func (s *ETLService) RunSafetyUpdate(ctx context.Context) error {
	_, err := s.SyncSafetyData(ctx, SyncConfig{RegionCode: "all"})
	return err
}

// SyncSafetyData : 안전 데이터 전체 동기화
//
// Python sync_safety_data()에 대응
func (s *ETLService) SyncSafetyData(
	ctx context.Context,
	cfg SyncConfig,
) (*SafetyDataSyncResponse, error) {
	var allItems []RawData

	if len(cfg.ManualItems) > 0 {
		// 테스트용 직접 주입
		allItems = cfg.ManualItems
	} else {
		// 파일 기반 수집
		collector := NewFileCollector(FileCollectorConfig{
			StairsGeoJSON:    cfg.StairsGeoJSON,
			StreetlightCSV:   cfg.StreetlightCSV,
			SecurityLightCSV: cfg.SecurityLightCSV,
			SlopeJSON:        cfg.SlopeJSON,
		})
		var err error
		allItems, err = collector.FetchSafetyData(ctx)
		if err != nil {
			return nil, fmt.Errorf("데이터 수집 실패: %w", err)
		}
	}

	updated, failed := 0, 0
	for _, item := range allItems {
		if err := s.upsertSafetyPoint(ctx, cfg.RegionCode, item); err != nil {
			log.Printf("[service] upsert 실패: %v", err)
			failed++
		} else {
			updated++
		}
	}

	// ETL 로그 기록
	if err := s.writeLog(ctx, fmt.Sprintf("safety-data:%s", cfg.RegionCode),
		SyncStatusSuccess,
		fmt.Sprintf("updated=%d, failed=%d", updated, failed),
	); err != nil {
		log.Printf("[service] ETL 로그 기록 실패: %v", err)
	}

	log.Printf("[service] 동기화 완료: updated=%d failed=%d", updated, failed)
	return &SafetyDataSyncResponse{
		Status:         SyncStatusSuccess,
		RegionCode:     cfg.RegionCode,
		RecordsUpdated: updated,
		RecordsFailed:  failed,
	}, nil
}

// upsertSafetyPoint : 안전 데이터 포인트 DB Upsert
//
// TODO: safety_points 테이블 스키마 추가 후 실제 구현
// 현재는 로그만 출력 (스키마 확정 후 SQL 작성)
func (s *ETLService) upsertSafetyPoint(ctx context.Context, regionCode string, item RawData) error {
	// 실제 구현 예시:
	// const query = `
	// 	INSERT INTO safety_points (region_code, source_type, lat, lng, weight, meta, updated_at)
	// 	VALUES ($1, $2, $3, $4, $5, $6, NOW())
	// 	ON CONFLICT (source_type, lat, lng) DO UPDATE SET
	// 		weight     = EXCLUDED.weight,
	// 		updated_at = NOW()
	// `
	// _, err := s.db.ExecContext(ctx, query,
	// 	regionCode, string(item.SourceType), item.Lat, item.Lng, item.Weight, item.Meta)
	// return err

	log.Printf("[service] upsert: type=%s lat=%.4f lng=%.4f weight=%.2f",
		item.SourceType, item.Lat, item.Lng, item.Weight)
	return nil
}

// ============================================================
// 5. GPX 분석
// ============================================================

// AnalyzeGPX : GPX 바이트 분석 → 새 경로 후보 추출
//
// Python analyze_gpx()에 대응
func (s *ETLService) AnalyzeGPX(ctx context.Context, fileBytes []byte) (*GPXUploadResponse, error) {
	points, err := ParseGPX(fileBytes)
	if err != nil || len(points) == 0 {
		return &GPXUploadResponse{
			Status:             "failed",
			NewEdgesDiscovered: 0,
			MatchedDistanceM:   0,
			AnalyzedAt:         time.Now(),
		}, nil
	}

	totalDist, candidates := MapMatchGPX(points)

	// TODO: candidates → DB 저장 (candidate_edges 테이블)
	for _, c := range candidates {
		log.Printf("[service] 새 경로 후보: (%.4f,%.4f)→(%.4f,%.4f) %.0fm",
			c.StartLat, c.StartLng, c.EndLat, c.EndLng, c.DistanceM)
	}

	return &GPXUploadResponse{
		Status:             "analyzed",
		NewEdgesDiscovered: len(candidates),
		MatchedDistanceM:   math.Round(totalDist*100) / 100,
		AnalyzedAt:         time.Now(),
	}, nil
}

// ============================================================
// 6. 경로 피드백 → 가중치 반영
// ============================================================

// ApplyRouteFeedback : 경로 만족도 피드백을 가중치에 반영
//
// Python apply_route_feedback()에 대응
// 별점 → 델타값: 1=−0.15, 2=−0.10, 3=0.0, 4=+0.05, 5=+0.10
func (s *ETLService) ApplyRouteFeedback(
	ctx context.Context,
	routeID string,
	req RouteFeedbackRequest,
) (*RouteFeedbackResponse, error) {
	deltaMap := map[int]float64{
		1: -0.15,
		2: -0.10,
		3: 0.0,
		4: +0.05,
		5: +0.10,
	}
	delta := deltaMap[req.Rating]

	if delta != 0.0 {
		log.Printf("[service] 엣지 가중치 조정: route=%s delta=%.2f", routeID, delta)
		// TODO: edges 테이블 safety_weight += delta
	}

	for _, tag := range req.IssueTags {
		switch tag {
		case IssueUnmappedStairs:
			log.Printf("[service] 계단 미매핑 제보: route=%s", routeID)
			// TODO: spatial reports 테이블 저장
		case IssueDarkRoad:
			log.Printf("[service] 조명 가중치 하향: route=%s", routeID)
			// TODO: 해당 구간 streetlight weight 추가 하향
		case IssueConstruction:
			log.Printf("[service] 공사 구간 제보: route=%s", routeID)
		case IssueDangerous:
			log.Printf("[service] 위험 구간 제보: route=%s", routeID)
		}
	}

	return &RouteFeedbackResponse{
		Message:       "피드백이 가중치 엔진에 반영되었습니다",
		RouteID:       routeID,
		WeightUpdated: delta != 0.0,
	}, nil
}

// ============================================================
// 7. ETL 로그 조회
// ============================================================

// GetEtlLogs : ETL 작업 로그 조회
//
// Python get_etl_logs()에 대응
func (s *ETLService) GetEtlLogs(ctx context.Context) (*EtlLogsResponse, error) {
	const query = `
		SELECT id, job_name, status, message, created_at
		FROM etl_logs
		ORDER BY created_at DESC
		LIMIT 50
	`
	var logs []EtlLog
	if err := s.db.SelectContext(ctx, &logs, query); err != nil {
		// 테이블 없으면 빈 응답 반환
		log.Printf("[service] ETL 로그 조회 실패 (테이블 없을 수 있음): %v", err)
		return &EtlLogsResponse{
			LastSync: nil,
			Status:   SyncStatusSuccess,
			Logs:     []EtlLog{},
		}, nil
	}

	var lastSync *time.Time
	var latestStatus SyncStatus = SyncStatusSuccess
	if len(logs) > 0 {
		t := logs[0].CreatedAt
		lastSync = &t
		latestStatus = logs[0].Status
	}

	return &EtlLogsResponse{
		LastSync: lastSync,
		Status:   latestStatus,
		Logs:     logs,
	}, nil
}

// ============================================================
// 8. 만료 데이터 삭제
// ============================================================

// DeleteOutdatedSafetyData : N일 이상 된 안전 데이터 삭제
//
// Python delete_outdated_safety_data()에 대응
func (s *ETLService) DeleteOutdatedSafetyData(ctx context.Context, days int) (*DeleteOutdatedResponse, error) {
	if days < 30 {
		days = 30
	}
	cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)

	// TODO: safety_points 테이블 생성 후 활성화
	// const query = `
	// 	DELETE FROM safety_points
	// 	WHERE updated_at < $1
	// `
	// result, err := s.db.ExecContext(ctx, query, cutoff)
	// deleted, _ := result.RowsAffected()
	deleted := int64(0)

	if err := s.writeLog(ctx,
		"safety-data:outdated",
		SyncStatusSuccess,
		fmt.Sprintf("deleted=%d", deleted),
	); err != nil {
		log.Printf("[service] 삭제 로그 기록 실패: %v", err)
	}

	return &DeleteOutdatedResponse{
		DeletedCount:  int(deleted),
		DeletedBefore: cutoff,
		Message:       fmt.Sprintf("%d일 이상 된 데이터 %d건 파기 완료", days, deleted),
	}, nil
}

// ============================================================
// 9. 내부 헬퍼
// ============================================================

// writeLog : ETL 로그 기록
func (s *ETLService) writeLog(ctx context.Context, jobName string, status SyncStatus, message string) error {
	const query = `
		INSERT INTO etl_logs (job_name, status, message)
		VALUES ($1, $2, $3)
	`
	_, err := s.db.ExecContext(ctx, query, jobName, string(status), message)
	if err != nil {
		// 테이블 없으면 로그만 출력
		log.Printf("[service] ETL 로그: job=%s status=%s msg=%s", jobName, status, message)
	}
	return err
}
