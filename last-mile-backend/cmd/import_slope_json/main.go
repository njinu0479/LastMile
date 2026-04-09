// 스트리밍으로 경사 샘플 JSON(배열)을 읽어 slope_samples에 적재한 뒤 edges.slope_grade를 갱신합니다.
//
//	go run ./cmd/import_slope_json -f scripts/slope_latlng_samples.json
//
// 입력: [ {"lat":..,"lng":..,"slope_deg":..}, ... ]  (WGS84, 도)
// 원본이 국토 GeoJSON(EPSG:5179)이면 scripts/convert_slope_geojson_to_samples.py 로 변환.
package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"last_mile_backend/internal/cmdprogress"

	"github.com/lib/pq"
)

type slopePoint struct {
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	SlopeDeg float64 `json:"slope_deg"`
}

func main() {
	path := flag.String("f", "", "경사 JSON 파일 경로 (배열)")
	flag.Parse()
	if *path == "" {
		log.Fatal("사용법: go run ./cmd/import_slope_json -f scripts/slope_latlng_samples.json")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL이 설정되어 있지 않습니다")
	}

	f, err := os.Open(*path)
	if err != nil {
		log.Fatalf("파일 열기 실패: %v", err)
	}
	defer f.Close()

	dec := json.NewDecoder(f)
	tok, err := dec.Token()
	if err != nil {
		log.Fatalf("JSON 시작 토큰 읽기 실패: %v", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		log.Fatalf("JSON 루트는 배열이어야 합니다, got %v", tok)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("DB 연결 실패: %v", err)
	}
	defer db.Close()

	var nCnt, eCnt int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM nodes WHERE is_active = true`).Scan(&nCnt); err != nil {
		log.Fatalf("nodes 개수 확인 실패: %v", err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM edges WHERE is_active = true`).Scan(&eCnt); err != nil {
		log.Fatalf("edges 개수 확인 실패: %v", err)
	}
	if nCnt == 0 || eCnt == 0 {
		log.Fatalf("활성 nodes/edges가 없습니다 (nodes=%d, edges=%d). OSM 시드(cmd/seed)를 먼저 실행하세요", nCnt, eCnt)
	}

	schemaSQL, err := os.ReadFile("scripts/sql/05_slope_samples.sql")
	if err != nil {
		log.Fatalf("스키마 SQL 읽기 실패 (last_mile_backend 에서 실행하세요): %v", err)
	}
	if _, err := db.Exec(string(schemaSQL)); err != nil {
		log.Fatalf("slope_samples 테이블 생성 실패: %v", err)
	}

	if _, err := db.Exec(`TRUNCATE slope_samples`); err != nil {
		log.Fatalf("TRUNCATE slope_samples 실패: %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}

	stmt, err := tx.Prepare(pq.CopyIn("slope_samples", "lat", "lng", "slope_deg"))
	if err != nil {
		log.Fatalf("COPY 준비 실패: %v", err)
	}

	n := 0
	for dec.More() {
		var p slopePoint
		if err := dec.Decode(&p); err != nil {
			_ = stmt.Close()
			log.Fatalf("JSON 디코드 실패 (행 %d): %v", n+1, err)
		}
		if _, err := stmt.Exec(p.Lat, p.Lng, p.SlopeDeg); err != nil {
			_ = stmt.Close()
			log.Fatalf("COPY 행 실패 (행 %d): %v", n+1, err)
		}
		n++
		if n%5000 == 0 {
			log.Printf("[import_slope_json] slope_samples 적재 %d건…", n)
		}
	}
	if _, err := stmt.Exec(); err != nil {
		_ = stmt.Close()
		log.Fatalf("COPY flush 실패: %v", err)
	}
	if err := stmt.Close(); err != nil {
		log.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}

	if _, err := dec.Token(); err != nil { // ']'
		log.Fatalf("JSON 배열 종료 실패: %v", err)
	}

	log.Printf("[import_slope_json] slope_samples 적재 완료: %d건", n)

	upSQL, err := os.ReadFile("scripts/sql/20_update_edges_slope_from_samples.sql")
	if err != nil {
		log.Fatalf("갱신 SQL 읽기 실패: %v", err)
	}
	log.Println("[import_slope_json] edges.slope_grade 갱신 SQL 실행 (대용량 그래프는 수 분)…")
	if err := cmdprogress.RunWithHeartbeat("경사 간선 SQL", 5*time.Second, func() error {
		_, e := db.Exec(string(upSQL))
		return e
	}); err != nil {
		log.Fatalf("edges.slope_grade 갱신 실패: %v", err)
	}

	fmt.Println("[import_slope_json] edges.slope_grade 갱신 완료")
}
