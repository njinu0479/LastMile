// etl/collector.go
// Last Mile 프로젝트 — ETL 데이터 수집 레이어
//
// Python loader.py의 Go 포팅:
//   - 계단    : OSM GeoJSON 파일 파싱
//   - 가로등  : CSV 파일 파싱 (data.go.kr)
//   - CCTV   : 보안등 CSV에서 필터링
//   - 경사도  : Shapefile 대신 고도 데이터 JSON으로 대체 (Go에 geopandas 없음)
//   - GPX    : 보행 기록 파싱 → 새 경로 후보 추출

package etl

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"strconv"
	"strings"
)

// ============================================================
// 1. 공통 데이터 구조
// ============================================================

// RawDataType : 데이터 소스 유형
type RawDataType string

const (
	DataTypeStairs      RawDataType = "stairs"
	DataTypeStreetlight RawDataType = "streetlight"
	DataTypeCCTV        RawDataType = "cctv"
	DataTypeSlope       RawDataType = "slope"
)

// RawData : 외부 소스에서 수집한 가공 전 안전 데이터
type RawData struct {
	SourceType RawDataType            `json:"source_type"`
	Lat        float64                `json:"lat"`
	Lng        float64                `json:"lng"`
	Weight     float64                `json:"weight"` // 0.0 (위험) ~ 1.0 (안전)
	Meta       map[string]interface{} `json:"meta"`
}

// GPXPoint : GPX 트랙 포인트
type GPXPoint struct {
	Lat  float64
	Lng  float64
	Ele  float64
	Time string
}

// NewEdgeCandidate : GPX 분석으로 발견된 새 경로 후보
type NewEdgeCandidate struct {
	StartLat  float64 `json:"start_lat"`
	StartLng  float64 `json:"start_lng"`
	EndLat    float64 `json:"end_lat"`
	EndLng    float64 `json:"end_lng"`
	DistanceM float64 `json:"distance_m"`
}

// ============================================================
// 2. Collector 인터페이스
// ============================================================

// Collector : 외부 데이터 수집 인터페이스
type Collector interface {
	FetchSafetyData(ctx context.Context) ([]RawData, error)
}

// ============================================================
// 3. FileCollector — 파일 기반 수집기 (운영용)
// ============================================================

// FileCollectorConfig : 파일 경로 설정
type FileCollectorConfig struct {
	StairsGeoJSON    string // OSM 계단 GeoJSON
	StreetlightCSV   string // 가로등 CSV
	SecurityLightCSV string // 보안등 CSV
	SlopeJSON        string // 경사도 JSON (Shapefile 대체)
}

// FileCollector : 파일에서 데이터를 수집하는 구현체
type FileCollector struct {
	cfg FileCollectorConfig
}

// NewFileCollector : 파일 기반 수집기 생성자
func NewFileCollector(cfg FileCollectorConfig) Collector {
	return &FileCollector{cfg: cfg}
}

// FetchSafetyData : 모든 소스에서 데이터를 수집하여 통합 반환
func (c *FileCollector) FetchSafetyData(ctx context.Context) ([]RawData, error) {
	var all []RawData

	// 계단
	if c.cfg.StairsGeoJSON != "" {
		stairs, err := ParseStairsGeoJSON(c.cfg.StairsGeoJSON)
		if err != nil {
			log.Printf("[collector] 계단 GeoJSON 파싱 실패: %v", err)
		} else {
			all = append(all, stairs...)
		}
	}

	// 가로등 + 보안등
	if c.cfg.StreetlightCSV != "" || c.cfg.SecurityLightCSV != "" {
		lights, err := ParseStreetlightsCSV(c.cfg.StreetlightCSV, c.cfg.SecurityLightCSV)
		if err != nil {
			log.Printf("[collector] 가로등 CSV 파싱 실패: %v", err)
		} else {
			all = append(all, lights...)
		}
	}

	// CCTV (보안등 CSV에서 필터링)
	if c.cfg.SecurityLightCSV != "" {
		cctvs, err := ParseCCTVsCSV(c.cfg.SecurityLightCSV)
		if err != nil {
			log.Printf("[collector] CCTV CSV 파싱 실패: %v", err)
		} else {
			all = append(all, cctvs...)
		}
	}

	// 경사도
	if c.cfg.SlopeJSON != "" {
		slopes, err := ParseSlopeJSON(c.cfg.SlopeJSON)
		if err != nil {
			log.Printf("[collector] 경사도 JSON 파싱 실패: %v", err)
		} else {
			all = append(all, slopes...)
		}
	}

	log.Printf("[collector] 전체 수집 완료: %d건", len(all))
	return all, nil
}

// ============================================================
// 4. MockCollector — 테스트용 가짜 수집기
// ============================================================

// MockCollector : 테스트용 고정 데이터 반환
type MockCollector struct{}

// NewMockCollector : Mock 수집기 생성자
func NewMockCollector() Collector {
	return &MockCollector{}
}

// FetchSafetyData : 테스트용 고정 데이터 반환
func (c *MockCollector) FetchSafetyData(ctx context.Context) ([]RawData, error) {
	return []RawData{
		{
			SourceType: DataTypeCCTV,
			Lat:        37.555, Lng: 126.937,
			Weight: 0.8,
			Meta:   map[string]interface{}{"관리번호": "CCTV-001"},
		},
		{
			SourceType: DataTypeStreetlight,
			Lat:        37.556, Lng: 126.938,
			Weight: 0.6,
			Meta:   map[string]interface{}{"조도": 300.0, "등종류": "가로등"},
		},
		{
			SourceType: DataTypeStairs,
			Lat:        37.557, Lng: 126.939,
			Weight: 0.2,
			Meta:   map[string]interface{}{"계단수": 15, "핸드레일": "yes"},
		},
	}, nil
}

// ============================================================
// 5. 계단 파싱 — OSM GeoJSON
// ============================================================

// stairsGeoJSON : OSM GeoJSON 구조
type stairsGeoJSON struct {
	Features []struct {
		ID       interface{} `json:"id"`
		Geometry struct {
			Coordinates []interface{} `json:"coordinates"`
		} `json:"geometry"`
		Properties struct {
			StepCount string `json:"step_count"`
			Surface   string `json:"surface"`
			Handrail  string `json:"handrail"`
			Lit       string `json:"lit"`
			Incline   string `json:"incline"`
			Indoor    string `json:"indoor"`
		} `json:"properties"`
	} `json:"features"`
}

// ParseStairsGeoJSON : OSM GeoJSON 파일에서 계단 데이터 파싱
//
// GeoJSON 좌표 순서: [경도, 위도] (lng, lat)
func ParseStairsGeoJSON(filePath string) ([]RawData, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("GeoJSON 파일 열기 실패: %w", err)
	}
	defer f.Close()

	var gj stairsGeoJSON
	if err := json.NewDecoder(f).Decode(&gj); err != nil {
		return nil, fmt.Errorf("GeoJSON 디코딩 실패: %w", err)
	}

	var result []RawData
	for _, feat := range gj.Features {
		coords := feat.Geometry.Coordinates
		if len(coords) < 2 {
			continue
		}

		// GeoJSON은 [경도, 위도] 순서
		lng, ok1 := toFloat(coords[0])
		lat, ok2 := toFloat(coords[1])
		if !ok1 || !ok2 || lat == 0 || lng == 0 {
			continue
		}

		// 핸드레일 없고 조명 없으면 더 위험
		weight := 0.2
		if feat.Properties.Handrail == "no" && feat.Properties.Lit == "no" {
			weight = 0.1
		}

		result = append(result, RawData{
			SourceType: DataTypeStairs,
			Lat:        lat,
			Lng:        lng,
			Weight:     weight,
			Meta: map[string]interface{}{
				"osm_id": fmt.Sprintf("%v", feat.ID),
				"계단수":    feat.Properties.StepCount,
				"표면":     feat.Properties.Surface,
				"핸드레일":   feat.Properties.Handrail,
				"조명":     feat.Properties.Lit,
				"경사방향":   feat.Properties.Incline,
				"실내여부":   feat.Properties.Indoor,
			},
		})
	}

	log.Printf("[collector] GeoJSON 계단 %d건 파싱 완료", len(result))
	return result, nil
}

// ============================================================
// 6. 가로등 파싱 — CSV (data.go.kr)
// ============================================================

// ParseStreetlightsCSV : 가로등 + 보안등 CSV 파싱
func ParseStreetlightsCSV(streetlightCSV, securityLightCSV string) ([]RawData, error) {
	var result []RawData

	if streetlightCSV != "" {
		rows, err := parseCSVFile(streetlightCSV, "가로등")
		if err != nil {
			log.Printf("[collector] 가로등 CSV 파싱 실패: %v", err)
		} else {
			result = append(result, rows...)
		}
	}

	if securityLightCSV != "" {
		rows, err := parseCSVFile(securityLightCSV, "보안등")
		if err != nil {
			log.Printf("[collector] 보안등 CSV 파싱 실패: %v", err)
		} else {
			result = append(result, rows...)
		}
	}

	log.Printf("[collector] 가로등 총 %d건 파싱 완료", len(result))
	return result, nil
}

// parseCSVFile : CSV 파일을 읽어 RawData 슬라이스로 변환
func parseCSVFile(path, lightType string) ([]RawData, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("CSV 파일 열기 실패 (%s): %w", path, err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.LazyQuotes = true

	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("CSV 헤더 읽기 실패: %w", err)
	}

	// 컬럼 인덱스 매핑 (다양한 컬럼명 대응)
	colIdx := buildColIndex(headers)
	log.Printf("[collector] %s CSV 컬럼: %v", lightType, headers)

	var result []RawData
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		lat := getColFloat(row, colIdx, "위도", "LAT", "lat")
		lng := getColFloat(row, colIdx, "경도", "LON", "lng")
		if lat == 0 || lng == 0 {
			continue
		}

		lux := getColFloat(row, colIdx, "조도(lux)", "조도", "LUX")
		if lux == 0 {
			lux = 300.0
		}
		weight := math.Min(lux/1000.0, 1.0)

		result = append(result, RawData{
			SourceType: DataTypeStreetlight,
			Lat:        lat,
			Lng:        lng,
			Weight:     math.Round(weight*10000) / 10000,
			Meta: map[string]interface{}{
				"관리번호": getCol(row, colIdx, "관리번호"),
				"조도":   lux,
				"등종류":  lightType,
			},
		})
	}

	return result, nil
}

// ============================================================
// 7. CCTV 파싱 — 보안등 CSV 필터링
// ============================================================

// ParseCCTVsCSV : 보안등 CSV에서 CCTV 항목 필터링
func ParseCCTVsCSV(securityLightCSV string) ([]RawData, error) {
	f, err := os.Open(securityLightCSV)
	if err != nil {
		return nil, fmt.Errorf("보안등 CSV 열기 실패: %w", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.LazyQuotes = true

	headers, err := reader.Read()
	if err != nil {
		return nil, err
	}
	colIdx := buildColIndex(headers)

	var result []RawData
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		// CCTV 포함 여부 판별
		hasCCTV := false
		for _, v := range row {
			lower := strings.ToLower(v)
			if strings.Contains(lower, "cctv") || strings.Contains(v, "카메라") {
				hasCCTV = true
				break
			}
		}
		if !hasCCTV {
			continue
		}

		lat := getColFloat(row, colIdx, "위도", "LAT", "lat")
		lng := getColFloat(row, colIdx, "경도", "LON", "lng")
		if lat == 0 || lng == 0 {
			continue
		}

		result = append(result, RawData{
			SourceType: DataTypeCCTV,
			Lat:        lat,
			Lng:        lng,
			Weight:     0.8,
			Meta: map[string]interface{}{
				"관리번호": getCol(row, colIdx, "관리번호"),
				"카메라수": getCol(row, colIdx, "카메라대수"),
			},
		})
	}

	log.Printf("[collector] CCTV %d건 파싱 완료", len(result))
	return result, nil
}

// ============================================================
// 8. 경사도 파싱 — JSON (Shapefile 대체)
// ============================================================

// SlopePoint : 경사도 JSON 포인트
type SlopePoint struct {
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	SlopeDeg float64 `json:"slope_deg"`
	ElevM    float64 `json:"elevation_m"`
}

// ParseSlopeJSON : 경사도 JSON 파일 파싱
//
// Shapefile(.shp) 파싱은 Go에서 별도 라이브러리 필요
// 운영 환경에서는 Python ETL로 shp → JSON 변환 후 이 함수 사용 권장
func ParseSlopeJSON(filePath string) ([]RawData, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("경사도 JSON 파일 열기 실패: %w", err)
	}
	defer f.Close()

	var points []SlopePoint
	if err := json.NewDecoder(f).Decode(&points); err != nil {
		return nil, fmt.Errorf("경사도 JSON 디코딩 실패: %w", err)
	}

	result := make([]RawData, 0, len(points))
	for _, pt := range points {
		// slope 0°→1.0, 15°→0.5, 30°+→0.1
		weight := math.Max(1.0-(pt.SlopeDeg/30.0), 0.1)
		weight = math.Round(weight*10000) / 10000

		result = append(result, RawData{
			SourceType: DataTypeSlope,
			Lat:        pt.Lat,
			Lng:        pt.Lng,
			Weight:     weight,
			Meta: map[string]interface{}{
				"elevation_m": pt.ElevM,
				"slope_deg":   pt.SlopeDeg,
			},
		})
	}

	log.Printf("[collector] 경사도 %d건 파싱 완료", len(result))
	return result, nil
}

// ============================================================
// 9. GPX 파싱 — 보행 기록 → 새 경로 후보 추출
// ============================================================

// gpxRoot : GPX XML 구조
type gpxRoot struct {
	XMLName xml.Name `xml:"gpx"`
	Tracks  []struct {
		Segments []struct {
			Points []struct {
				Lat  string `xml:"lat,attr"`
				Lon  string `xml:"lon,attr"`
				Ele  string `xml:"ele"`
				Time string `xml:"time"`
			} `xml:"trkpt"`
		} `xml:"trkseg"`
	} `xml:"trk"`
}

// ParseGPX : GPX 바이트 슬라이스 파싱
func ParseGPX(data []byte) ([]GPXPoint, error) {
	var root gpxRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("GPX 파싱 실패: %w", err)
	}

	var points []GPXPoint
	for _, trk := range root.Tracks {
		for _, seg := range trk.Segments {
			for _, pt := range seg.Points {
				lat, _ := strconv.ParseFloat(pt.Lat, 64)
				lng, _ := strconv.ParseFloat(pt.Lon, 64)
				ele, _ := strconv.ParseFloat(pt.Ele, 64)
				points = append(points, GPXPoint{
					Lat:  lat,
					Lng:  lng,
					Ele:  ele,
					Time: pt.Time,
				})
			}
		}
	}

	return points, nil
}

// MapMatchGPX : GPX 포인트에서 새 경로 후보 추출
//
// 100m 이상 이격된 연속 포인트 쌍을 새 경로 후보로 간주
func MapMatchGPX(points []GPXPoint) (totalDistM float64, candidates []NewEdgeCandidate) {
	for i := 0; i < len(points)-1; i++ {
		p1, p2 := points[i], points[i+1]
		dist := haversineM(p1.Lat, p1.Lng, p2.Lat, p2.Lng)
		totalDistM += dist

		if dist > 100 {
			candidates = append(candidates, NewEdgeCandidate{
				StartLat:  p1.Lat,
				StartLng:  p1.Lng,
				EndLat:    p2.Lat,
				EndLng:    p2.Lng,
				DistanceM: dist,
			})
		}
	}
	return totalDistM, candidates
}

// ============================================================
// 10. 유틸리티
// ============================================================

// haversineM : 두 좌표 간 거리 계산 (미터)
func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const R = 6371000.0
	p1 := lat1 * math.Pi / 180
	p2 := lat2 * math.Pi / 180
	dp := (lat2 - lat1) * math.Pi / 180
	dl := (lng2 - lng1) * math.Pi / 180
	a := math.Sin(dp/2)*math.Sin(dp/2) +
		math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * R * math.Asin(math.Sqrt(a))
}

// buildColIndex : CSV 헤더에서 컬럼명 → 인덱스 맵 생성
func buildColIndex(headers []string) map[string]int {
	m := make(map[string]int, len(headers))
	for i, h := range headers {
		m[strings.TrimSpace(h)] = i
	}
	return m
}

// getColFloat : 여러 후보 컬럼명 중 존재하는 컬럼의 float64 값 반환
func getColFloat(row []string, colIdx map[string]int, candidates ...string) float64 {
	for _, c := range candidates {
		if idx, ok := colIdx[c]; ok && idx < len(row) {
			v, err := strconv.ParseFloat(strings.TrimSpace(row[idx]), 64)
			if err == nil {
				return v
			}
		}
	}
	return 0
}

// getCol : 여러 후보 컬럼명 중 존재하는 컬럼의 string 값 반환
func getCol(row []string, colIdx map[string]int, candidates ...string) string {
	for _, c := range candidates {
		if idx, ok := colIdx[c]; ok && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
	}
	return ""
}

// toFloat : interface{}를 float64로 변환
func toFloat(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case string:
		f, err := strconv.ParseFloat(val, 64)
		return f, err == nil
	}
	return 0, false
}
