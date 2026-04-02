// 간선 속성만 DB에서 다시 계산합니다 (노드/간선 구조는 건드리지 않음).
//
//	go run ./cmd/enrich_edges
//
// - density: 00_create_safety_tables + 10_update_edge_safety_density
//   (cctv_points / security_lights 근접 → cctv_density, light_density)
// - slope: slope_samples 건수 > 0 일 때만 20_update_edges_slope_from_samples
//
// DATABASE_URL 필수. last_mile_backend 디렉터리에서 실행.
package main

import (
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"last_mile_backend/internal/cmdprogress"

	_ "github.com/lib/pq"
)

func main() {
	skipDensity := flag.Bool("skip-density", false, "CCTV·가로등 밀도 갱신 생략")
	skipSlope := flag.Bool("skip-slope", false, "경사 샘플 기반 slope_grade 갱신 생략")
	sqlDir := flag.String("sql-dir", "scripts/sql", "SQL 디렉터리 (작업 디렉터리 기준)")
	flag.Parse()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL이 설정되어 있지 않습니다")
	}

	wd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	dir := *sqlDir
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(wd, dir)
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	readSQL := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			log.Fatalf("SQL 읽기 %s: %v", name, err)
		}
		return string(b)
	}

	if !*skipDensity {
		log.Println("[enrich_edges] 안전 POI 테이블 + 간선 밀도( CCTV / 가로등 ) 갱신…")
		if _, err := db.Exec(readSQL("00_create_safety_tables.sql")); err != nil {
			log.Fatalf("00_create_safety_tables: %v", err)
		}
		log.Println("[enrich_edges] 10_update_edge_safety_density (간선 수에 따라 수 분 걸릴 수 있음)…")
		if err := cmdprogress.RunWithHeartbeat("간선 밀도 SQL", 5*time.Second, func() error {
			_, e := db.Exec(readSQL("10_update_edge_safety_density.sql"))
			return e
		}); err != nil {
			log.Fatalf("10_update_edge_safety_density: %v", err)
		}
		log.Println("[enrich_edges] 밀도 갱신 완료")
	}

	if !*skipSlope {
		if _, err := db.Exec(readSQL("05_slope_samples.sql")); err != nil {
			log.Fatalf("05_slope_samples: %v", err)
		}
		var n int64
		if err := db.QueryRow(`SELECT COUNT(*) FROM slope_samples`).Scan(&n); err != nil {
			if strings.Contains(err.Error(), "does not exist") {
				log.Println("[enrich_edges] slope_samples 없음 — 경사 단계 생략")
			} else {
				log.Fatalf("slope_samples COUNT: %v", err)
			}
		} else if n == 0 {
			log.Println("[enrich_edges] slope_samples 0건 — slope_grade 갱신 생략 (기존 값 유지)")
		} else {
			log.Printf("[enrich_edges] 20_update_edges_slope_from_samples (샘플 %d건, 간선 수에 따라 수 분)…", n)
			if err := cmdprogress.RunWithHeartbeat("경사 간선 SQL", 5*time.Second, func() error {
				_, e := db.Exec(readSQL("20_update_edges_slope_from_samples.sql"))
				return e
			}); err != nil {
				log.Fatalf("20_update_edges_slope_from_samples: %v", err)
			}
			log.Println("[enrich_edges] slope_grade 갱신 완료")
		}
	}

	fmt.Println("[ok] enrich_edges 완료 — 경로 엔진용 edges 속성 반영됨")
}
