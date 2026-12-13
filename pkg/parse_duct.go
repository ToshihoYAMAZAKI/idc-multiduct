package pkg

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
)

// ZSpan はGeoJSONの「始点N（区間長）」「土冠N」のペア
type ZSpan struct {
	Length float64  // スパン長 (始点N)
	Cover  float64  // 終点側の土被り (土冠N)
	Elv    *float64 // その地点固有の地盤標高 (標高Nがある場合)
}

// DuctFeature は新しい管路情報GeoJSONの1レコードを表す
// type DuctFeature struct {
// 	Type       string `json:"type"`
// 	Properties struct {
// 		ID      int      `json:"id"`
// 		Section string   `json:"区間"`
// 		Total   *int     `json:"総孔数"`
// 		Rows    *int     `json:"段数"`
// 		Mate1   *string  `json:"管種"`
// 		Diam1   *float64 `json:"管径"`
// 		Cols1   *int     `json:"条数"`
// 		Mate2   *string  `json:"管種"`
// 		Diam2   *float64 `json:"管径"`
// 		Cols2   *int     `json:"条数"`
// 		Elv1    *float64 `json:"標高1"`
// 		S1      *float64 `json:"始点1"`
// 		C1      *float64 `json:"土冠1:`
// 		S2      *float64 `json:"始点2"`
// 		C2      *float64 `json:"土冠2:`
// 		S3      *float64 `json:"始点3"`
// 		C3      *float64 `json:"土冠3:`
// 		S4      *float64 `json:"始点4"`
// 		C4      *float64 `json:"土冠4:`
// 		S5      *float64 `json:"始点5"`
// 		C5      *float64 `json:"土冠5:`
// 		S6      *float64 `json:"始点6"`
// 		C6      *float64 `json:"土冠6:`
// 		S7      *float64 `json:"始点7"`
// 		C7      *float64 `json:"土冠7:`
// 		S8      *float64 `json:"始点8"`
// 		C8      *float64 `json:"土冠8:`
// 	} `json:"properties"`
// 	Geometry struct {
// 		Type        string        `json:"type"`
// 		Coordinates [][][]float64 `json:"coordinates"`
// 	} `json:"geometry"`
// }

type DuctData struct {
	ID int
	Section string
	Rows    int
	Mate1   string
	Diam1   float64
	Cols1   int
	Mate2   string
	Diam2   float64
	Cols2   int
	BaseElv *float64    // 路線基準標高 (標高1)
	ZSpans  []ZSpan     // 縦断変化点リスト (任意個数)
	Coords  [][]float64 // 平面直角座標 [X(東), Y(北)] (m単位)
	Valid   bool        // 総孔数や段数がnullの未整備データをスキップするためのフラグ
}

type rawFeature struct {
	Type       string                 `json:"type"`
	Properties map[string]interface{} `json:"properties"`
	Geometry   struct {
		Type        string          `json:"type"`
		Coordinates [][][]float64 `json:"coordinates"`
	} `json:"geometry"`
}

func getFloat(m map[string]interface{}, key string) (float64, bool) {
	if v, ok := m[key]; ok && v != nil {
		if f, ok := v.(float64); ok {
			return f, true
		}
	}
	return 0, false
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok && v != nil {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// LonLatToPlane7 は経緯度(WGS84)を平面直角座標系 第7系(m)に簡易投影変換する
// (名古屋市周辺の数km範囲であれば数mm以内の精度で高速に変換可能)
func LonLatToPlane7(lon, lat float64) (x, y float64) {
	// 第７系原点: 北緯36度00分、東経137度10分
	lat0 := 36.0 * math.Pi / 180.0
	lon0 := (137.0 + 10.0/60.0) * math.Pi / 180.0
	phi := lat * math.Pi / 180.0
	lam := lon * math.Pi / 180.0

	// GRS80楕円体パラメータ
	a := 6378137.0
	f := 1.0 / 298.257222101
	e2 := f * (2.0 - f)

	sinLat0 := math.Sin(lat0)
	W := math.Sqrt(1.0 - e2*sinLat0*sinLat0)
	M := a * (1.0 - e2) / math.Pow(W, 3) // 子午線曲率半径
	N := a / W                           // 卯酉線曲率半径

	// 数学座標系（X=東、Y=北）として返す
	x = N * math.Cos(lat0) * (lam - lon0)
	y = M * (phi - lat0)
	return x, y
}

// ParseDuctJSON は任意数の変化点・区間別標高に対応した管路パーサー
func ParseDuctJSON(jStr string) DuctData {
	var raw rawFeature
	if err := json.Unmarshal([]byte(jStr), &raw); err != nil {
		log.Println("ParseDuctJSON error:", err)
		return DuctData{Valid: false}
	}

	p := raw.Properties
	rowsF, hasRows := getFloat(p, "段数")
	diam1, hasDiam1 := getFloat(p, "管径1")
	// 段数や総孔数がnullのデータはモデリング対象外としてスキップ
	if !hasRows || !hasDiam1 || len(raw.Geometry.Coordinates) == 0 {
		return DuctData{Valid: false}
	}

	d := DuctData{
		Section: getString(p, "区間"),
		Rows:    int(rowsF),
		Mate1: getString(p, "管種1"),
		Diam1:   diam1,
		Mate2: getString(p, "管種2"),
		Valid:   true,
	}
	if idF, ok := getFloat(p, "id"); ok {
		d.ID = int(idF)
	}
	if c1, ok := getFloat(p, "条数1"); ok {
		d.Cols1 = int(c1)
	}
	if d2, ok := getFloat(p, "管径2"); ok {
		d.Diam2 = d2
	}
	if c2, ok := getFloat(p, "条数2"); ok {
		d.Cols2 = int(c2)
	}
	if elv1, ok := getFloat(p, "標高1"); ok {
		d.BaseElv = &elv1
	}

	// 始点1〜8 と 土冠1〜8 をスライスに格納
	// sList := []*float64{p.S1, p.S2, p.S3, p.S4, p.S5, p.S6, p.S7, p.S8}
	// cList := []*float64{p.C1, p.C2, p.C3, p.C4, p.C5, p.C6, p.C7, p.C8}
	// for i := 0; i < 8; i++ {
	// 	if sList[i] != nil && cList[i] != nil {
	// 		d.ZSpans = append(d.ZSpans, ZSpan{Length: *sList[i], Cover: *cList[i]})
	// 	}
	// }

	// 連番 (1, 2, 3...) で「始点N」「土冠N」「標高N」が存在する限り動的に取得
	for idx := 1; ; idx++ {
		sKey := fmt.Sprintf("始点%d", idx)
		cKey := fmt.Sprintf("土冠%d", idx)
		eKey := fmt.Sprintf("標高%d", idx)

		sVal, hasS := getFloat(p, sKey)
		cVal, hasC := getFloat(p, cKey)

		// 始点N と 土冠N の両方が存在しなければループ終了
		if !hasS || !hasC {
			// もし連番の途中にnullが混ざる可能性がある場合は idx <= 50 などの上限ループにして continue に変更
			if idx > 50 {
				break
			}
			continue
		}

		span := ZSpan{
			Length: sVal,
			Cover:  cVal,
		}
		if eVal, hasE := getFloat(p, eKey); hasE {
			elvCopy := eVal
			span.Elv = &elvCopy
		}
		d.ZSpans = append(d.ZSpans, span)
	}

	// MultiLineStringの最初のラインを経緯度→平面直角座標(m)へ変換
	for _, pt := range raw.Geometry.Coordinates[0] {
		if len(pt) >= 2 {
			px, py := LonLatToPlane7(pt[0], pt[1])
			d.Coords = append(d.Coords, []float64{px, py})
		}
	}

	return d
}
