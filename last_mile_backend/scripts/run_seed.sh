#!/usr/bin/env bash
# scripts/run_seed.sh
# 서울 4구역 OSM 데이터 시딩 + 구역별 리포트 + 종합 리포트 생성

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

TIMESTAMP=$(date +%Y%m%d_%H%M%S)
REPORT_DIR="$ROOT_DIR/var/reports"
SUMMARY_FILE="$REPORT_DIR/summary_${TIMESTAMP}.txt"

mkdir -p "$REPORT_DIR"

REGIONS=("seoul_nw" "seoul_ne" "seoul_sw" "seoul_se")
REGION_NAMES=("서울 북서 (은평/마포/서대문)" "서울 북동 (성북/노원/도봉)" "서울 남서 (영등포/구로/금천)" "서울 남동 (강남/송파/강동)")

TOTAL_NODES=0
TOTAL_EDGES=0
TOTAL_SKIPPED=0
TOTAL_WAYS=0
START_ALL=$(date +%s)

echo "================================================" | tee "$SUMMARY_FILE"
echo "  Last Mile OSM Seed — 종합 리포트"             | tee -a "$SUMMARY_FILE"
echo "  실행 시각: $(date '+%Y-%m-%d %H:%M:%S')"      | tee -a "$SUMMARY_FILE"
echo "================================================" | tee -a "$SUMMARY_FILE"
echo "" | tee -a "$SUMMARY_FILE"

for i in "${!REGIONS[@]}"; do
    REGION="${REGIONS[$i]}"
    NAME="${REGION_NAMES[$i]}"
    FILE="$ROOT_DIR/raw/osm/${REGION}.json"
    REGION_REPORT="$REPORT_DIR/${REGION}_${TIMESTAMP}.txt"

    echo "──────────────────────────────────────────────" | tee -a "$SUMMARY_FILE"
    echo "  [$((i+1))/4] $NAME"                          | tee -a "$SUMMARY_FILE"
    echo "──────────────────────────────────────────────" | tee -a "$SUMMARY_FILE"

    # 개별 리포트 헤더
    echo "================================================" > "$REGION_REPORT"
    echo "  Last Mile OSM Seed — 구역 리포트"            >> "$REGION_REPORT"
    echo "  구역    : $NAME"                              >> "$REGION_REPORT"
    echo "  파일    : $FILE"                              >> "$REGION_REPORT"
    echo "  시각    : $(date '+%Y-%m-%d %H:%M:%S')"      >> "$REGION_REPORT"
    echo "================================================" >> "$REGION_REPORT"
    echo "" >> "$REGION_REPORT"

    if [ ! -f "$FILE" ]; then
        MSG="  ⚠️  파일 없음, 스킵"
        echo "$MSG" | tee -a "$SUMMARY_FILE"
        echo "$MSG" >> "$REGION_REPORT"
        echo "" | tee -a "$SUMMARY_FILE"
        continue
    fi

    START=$(date +%s)

    # seed 실행 — stdout + stderr 모두 캡처
    LOG=$(OSM_FILE="$FILE" go run ./cmd/seed/ 2>&1)
    EXIT_CODE=$?

    END=$(date +%s)
    ELAPSED=$((END - START))

    # 전체 로그를 개별 리포트에 기록
    echo "[전체 실행 로그]" >> "$REGION_REPORT"
    echo "$LOG"            >> "$REGION_REPORT"
    echo ""                >> "$REGION_REPORT"

    # 수치 추출
    NODES=$(echo "$LOG" | grep -E "✅ 완료" | grep -oP "총 nodes: \K[0-9]+")
    EDGES=$(echo "$LOG" | grep -E "✅ 완료" | grep -oP "총 edges: \K[0-9]+")
    WAYS=$(echo "$LOG"  | grep -E "✅ 완료" | grep -oP "처리된 way 수: \K[0-9]+")
    SKIPPED=$(echo "$LOG" | grep -E "건 스킵"        | grep -oE "^[0-9]+" | awk '{s+=$1} END{print s}')

    NODES=${NODES:-0}
    EDGES=${EDGES:-0}
    WAYS=${WAYS:-0}
    SKIPPED=${SKIPPED:-0}

    TOTAL_NODES=$((TOTAL_NODES + NODES))
    TOTAL_EDGES=$((TOTAL_EDGES + EDGES))
    TOTAL_WAYS=$((TOTAL_WAYS + WAYS))
    TOTAL_SKIPPED=$((TOTAL_SKIPPED + SKIPPED))

    if [ $EXIT_CODE -eq 0 ]; then
        STATUS="✅ 성공"
    else
        STATUS="❌ 실패"
    fi

    # 요약 출력 (터미널 + 종합 리포트)
    echo "  상태       : $STATUS"       | tee -a "$SUMMARY_FILE"
    echo "  소요 시간  : ${ELAPSED}초"  | tee -a "$SUMMARY_FILE"
    echo "  Way 수     : $WAYS"         | tee -a "$SUMMARY_FILE"
    echo "  Nodes 삽입 : $NODES"        | tee -a "$SUMMARY_FILE"
    echo "  Edges 삽입 : $EDGES"        | tee -a "$SUMMARY_FILE"
    echo "  Edges 스킵 : $SKIPPED"      | tee -a "$SUMMARY_FILE"
    echo "  개별 리포트: $REGION_REPORT"| tee -a "$SUMMARY_FILE"
    echo "" | tee -a "$SUMMARY_FILE"

    # 개별 리포트 요약 섹션
    echo "[요약]"                              >> "$REGION_REPORT"
    echo "  상태       : $STATUS"              >> "$REGION_REPORT"
    echo "  소요 시간  : ${ELAPSED}초"         >> "$REGION_REPORT"
    echo "  Way 수     : $WAYS"               >> "$REGION_REPORT"
    echo "  Nodes 삽입 : $NODES"              >> "$REGION_REPORT"
    echo "  Edges 삽입 : $EDGES"              >> "$REGION_REPORT"
    echo "  Edges 스킵 : $SKIPPED (구역 경계)">> "$REGION_REPORT"

    echo "  ✅ 개별 리포트 저장: $REGION_REPORT"
    echo ""
done

END_ALL=$(date +%s)
ELAPSED_ALL=$((END_ALL - START_ALL))

# DB 실제 카운트 확인
DB_NODES=$(psql -U last_mile_user -d last_mile -t -c "SELECT COUNT(*) FROM nodes;" 2>/dev/null | tr -d ' ')
DB_EDGES=$(psql -U last_mile_user -d last_mile -t -c "SELECT COUNT(*) FROM edges;" 2>/dev/null | tr -d ' ')
DB_NODES=${DB_NODES:-"조회 실패"}
DB_EDGES=${DB_EDGES:-"조회 실패"}

echo "================================================" | tee -a "$SUMMARY_FILE"
echo "  최종 종합 리포트"                               | tee -a "$SUMMARY_FILE"
echo "================================================" | tee -a "$SUMMARY_FILE"
echo "  총 소요 시간    : ${ELAPSED_ALL}초"             | tee -a "$SUMMARY_FILE"
echo "  총 Way 수       : $TOTAL_WAYS"                  | tee -a "$SUMMARY_FILE"
echo "  총 Nodes 삽입   : $TOTAL_NODES"                 | tee -a "$SUMMARY_FILE"
echo "  총 Edges 삽입   : $TOTAL_EDGES"                 | tee -a "$SUMMARY_FILE"
echo "  총 Edges 스킵   : $TOTAL_SKIPPED"               | tee -a "$SUMMARY_FILE"
echo "  ─────────────────────────────────────────"      | tee -a "$SUMMARY_FILE"
echo "  DB 실제 nodes   : $DB_NODES"                    | tee -a "$SUMMARY_FILE"
echo "  DB 실제 edges   : $DB_EDGES"                    | tee -a "$SUMMARY_FILE"
echo "================================================" | tee -a "$SUMMARY_FILE"
echo "  종합 리포트     : $SUMMARY_FILE"                | tee -a "$SUMMARY_FILE"
echo "================================================" | tee -a "$SUMMARY_FILE"

echo ""
echo "📄 종합 리포트 저장됨: $SUMMARY_FILE"
echo "📁 개별 리포트 폴더 : $REPORT_DIR"