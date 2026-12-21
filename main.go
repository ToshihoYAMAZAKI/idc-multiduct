package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"math"
	"myapp/pkg"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/google/uuid"
)

type TextStyle struct {
	Bold      bool
	Italic    bool
	Monospace bool
}

type ZProfile struct {
	Dist float64 // 始点からの平面累積距離 (m)
	Z    float64 // 管中心高または管底高 (m)
}

// divegeomはGeoJSONファイルからデータがある行のみを抽出してファイルに書き出す
func divegeom(fn string) error {
	rfl, er := os.Open(fn)
	if er != nil {
		log.Fatal(er)
	}
	defer rfl.Close()

	if f, err := os.Stat("data"); os.IsNotExist(err) || !f.IsDir() {
		os.MkdirAll("data", os.ModePerm)
	} else {
		log.Println("存在します")
	}

	wfl, er := os.Create("data/pipe_list.txt")
	if er != nil {
		log.Fatal(er)
	}
	defer wfl.Close()

	hfl, er := os.Create("data/manhole_list.txt")
	if er != nil {
		log.Fatal(er)
	}
	defer hfl.Close()

	bfl, er := os.Create("data/box_list.txt")
	if er != nil {
		log.Fatal(er)
	}
	defer bfl.Close()

	r := bufio.NewReader(rfl)
	w := bufio.NewWriter(wfl)
	h := bufio.NewWriter(hfl)
	b := bufio.NewWriter(bfl)

	for {
		row, er := r.ReadString('\n')
		if er != nil && er != io.EOF {
			log.Fatal(er)
		}
		if er == io.EOF && len(row) == 0 {
			break
		}
		if strings.Contains(row, "\"区間\"") {
			_, er = w.WriteString(row)
			if er != nil {
				log.Fatal(er)
			}
			// MultiLineStringをLineStringに置換する
			// if strings.Contains(row, "[ [ [") {
			// 	row = strings.Replace(row, "[ [ [", "[ [", 1)
			// 	row = strings.Replace(row, "] ] ]", "] ]", 1)
			// }
			w.Flush()
		}
		if strings.Contains(row, "KATASHIKI") {
			_, er = h.WriteString(row)
			if er != nil {
				log.Fatal(er)
			}
			// MultiPointをPointに置換する
			if strings.Contains(row, "[ [") {
				row = strings.Replace(row, "[ [", "[", 1)
				row = strings.Replace(row, "] ]", "]", 1)
			}
			h.Flush()
		}
		if strings.Contains(row, "EQUIP") {
			_, er = b.WriteString(row)
			if er != nil {
				log.Fatal(er)
			}
			b.Flush()
		}
	}
	if er := w.Flush(); er != nil {
		return er
	}
	if er := h.Flush(); er != nil {
		return er
	}
	if er := b.Flush(); er != nil {
		return er
	}
	return nil
}

// buildZProfiles は各スパンの終点側土被りと、地点別または基準の標高からZ変化点を作成する
func buildZProfiles(duct pkg.DuctData, globalBaseElv float64, totalPlanLen float64) []ZProfile {
	// 適用する基準標高の決定（レコードの標高1があれば更新、なければ全体基準標高を使用）
	currentElv := globalBaseElv
	if duct.BaseElv != nil {
		currentElv = *duct.BaseElv
	}
	if len(duct.ZSpans) == 0 {
		// 土冠データがない場合はデフォルト深さ -1.5m で水平とする
		return []ZProfile{
			{Dist: 0.0, Z: currentElv - 1.5},
			{Dist: totalPlanLen, Z: currentElv - 1.5},
		}
	}

	var profiles []ZProfile
	cumDist := 0.0

	// 始点 (0.0m) の高さ：第1スパンの基準標高 - 第1スパン終点の土冠1
	firstElv := currentElv
	if duct.ZSpans[0].Elv != nil {
		firstElv = *duct.ZSpans[0].Elv
	}
	profiles = append(profiles, ZProfile{
		Dist: 0.0,
		Z:    firstElv - duct.ZSpans[0].Cover,
	})

	// 各スパンの終点における累積距離と高さを追加
	for _, sp := range duct.ZSpans {
		cumDist += sp.Length
		// 区間（変化点）ごとに異なる標高Nが設定されていればそちらを優先
		if sp.Elv != nil {
			currentElv = *sp.Elv
		}
		profiles = append(profiles, ZProfile{
			Dist: cumDist,
			Z:    currentElv - sp.Cover,
		})
	}

	// 縦断の合計延長が平面延長より短い場合、終点まで最後の高さを維持
	if cumDist < totalPlanLen {
		lastZ := profiles[len(profiles)-1].Z
		profiles = append(profiles, ZProfile{
			Dist: totalPlanLen,
			Z:    lastZ})
	}
	return profiles
}

// time2str現在時間を文字列に変換する
func time2str(t time.Time) string {
	// レシーバーtを、"YYYY-MM-DDTHH-MM-SSZZZZ"という形の文字列に変換する
	return t.Format("2006-01-02T15:04:05Z07:00")
}

// tude2strはint型配列の緯度経度を文字型配列に変換する
func tude2str(array [4]int) (result string) {
	strarry := make([]string, len(array))
	for i, num := range array {
		strarry[i] = strconv.Itoa(num)
	}
	result = strings.Join(strarry, ", ")
	return result
}

// mkuuidはbase64によるユニークなUUIDを生成する
func mkuuid() (idstr string) {
	uuid, er := uuid.NewRandom()
	if er != nil {
		panic(er)
	}
	str := base64.StdEncoding.EncodeToString(uuid[:])
	idstr = string([]rune(str)[:22])

	return idstr
}

// distVertsは２頂点間の距離を計算する
func distVerts(x1, y1, x2, y2 float64) (dist float64) {
	dist = math.Sqrt(math.Pow((x1-x2), 2) + math.Pow((y1-y2), 2))
	// log.Println("dist=", dist)
	return dist
}

// merge3DPathMM は平面折れ点と縦断変化点を統合し、mm単位の最小3D座標リストを返す
func merge3DPathMM(path2D [][]float64, zProfiles []ZProfile) [][]float64 {
	if len(path2D) < 2 || len(zProfiles) == 0 {
		return nil
	}

	// 1. 平面頂点の累積距離 (m)
	xyDists := make([]float64, len(path2D))
	xyDists[0] = 0.0
	for i := 1; i < len(path2D); i++ {
		xyDists[i] = xyDists[i-1] + distVerts(path2D[i-1][0], path2D[i-1][1], path2D[i][0], path2D[i][1])
	}
	totalLen := xyDists[len(xyDists)-1]

	// 2. 平面・縦断の全変化点距離を収集してソート
	var allDists []float64
	allDists = append(allDists, xyDists...)
	for _, zp := range zProfiles {
		if zp.Dist >= 0 && zp.Dist <= totalLen {
			allDists = append(allDists, zp.Dist)
		}
	}
	sort.Float64s(allDists)

	// バブルソートまたは sort.Float64s
	// for i := 0; i < len(allDists)-1; i++ {
	// 	for j := 1; j < len(allDists); j++ {
	// 		if allDists[i] > allDists[j] {
	// 			allDists[i], allDists[j] = allDists[j], allDists[i]
	// 		}
	// 	}
	// }

	// 3. 重複排除（誤差 1mm = 0.001m 未満）
	var uniqueDists []float64
	for _, d := range allDists {
		if len(uniqueDists) == 0 || math.Abs(d-uniqueDists[len(uniqueDists)-1]) > 1e-3 {
			uniqueDists = append(uniqueDists, d)
		}
	}

	// 4. 線形補間して mm 単位の [X, Y, Z] を生成
	var pathMM [][]float64
	for _, d := range uniqueDists {
		// 平面座標の補間
		var x, y float64
		if d <= 0 {
			x, y = path2D[0][0], path2D[0][1]
		} else if d >= totalLen {
			last := len(path2D) - 1
			x, y = path2D[last][0], path2D[last][1]
		} else {
			for i := 1; i < len(xyDists); i++ {
				if d <= xyDists[i] {
					t := (d - xyDists[i-1]) / (xyDists[i] - xyDists[i-1])
					x = path2D[i-1][0] + t*(path2D[i][0]-path2D[i-1][0])
					y = path2D[i-1][1] + t*(path2D[i][1]-path2D[i-1][1])
					break
				}
			}
		}

		// 縦断座標の補間
		var z float64
		if d <= zProfiles[0].Dist {
			z = zProfiles[0].Z
		} else if d >= zProfiles[len(zProfiles)-1].Dist {
			z = zProfiles[len(zProfiles)-1].Z
		} else {
			for i := 1; i < len(zProfiles); i++ {
				if d <= zProfiles[i].Dist {
					t := (d - zProfiles[i-1].Dist) / (zProfiles[i].Dist - zProfiles[i-1].Dist)
					z = zProfiles[i-1].Z + t*(zProfiles[i].Z-zProfiles[i-1].Z)
					break
				}
			}
		}

		pathMM = append(pathMM, []float64{x * 1000.0, y * 1000.0, z * 1000.0})
	}
	return pathMM
}

// mkIfcMultiDuct は 1列目150φ・2〜4列目125φ の4列×3段多条管をIFC2x3で出力する
// mkIfcMultiDuct は web-ifc で確実に表示される IFCEXTRUDEDAREASOLID 形式で4列×3段多条管を出力する
// func mkIfcMultiDuct(fl *os.File, num, danmen, zaimate, year string, hash int, pitchX, pitchY float64, pathMM [][]float64) (strhs, hsend int) {
func mkIfcMultiDuct(fl *os.File, duct pkg.DuctData, hash int, pathMM [][]float64) (strhs, hsend int) {
	if len(pathMM) < 2 {
		return hash, hash
	}
	curr := hash
	next := func() int {
		curr++
		return curr
	}

	// 1. IFCBUILDINGSTOREY とローカル配置
	bsID := mkuuid()
	strhs = next()
	stlc := next()
	p3d := next()
	pt0 := next()
	dirZ := next()
	dirX := next()

	fl.WriteString(fmt.Sprintf("#%d = IFCBUILDINGSTOREY('%s', #2, '%s', $, $, #%d, $, '', .ELEMENT., 0);\n", strhs, bsID, duct.Section, stlc))
	fl.WriteString(fmt.Sprintf("#%d = IFCLOCALPLACEMENT(#31, #%d);\n", stlc, p3d))
	fl.WriteString(fmt.Sprintf("#%d = IFCAXIS2PLACEMENT3D(#%d, #%d, #%d);\n", p3d, pt0, dirZ, dirX))
	fl.WriteString(fmt.Sprintf("#%d = IFCCARTESIANPOINT((0., 0., 0.));\n", pt0))
	fl.WriteString(fmt.Sprintf("#%d = IFCDIRECTION((0., 0., 1.));\n", dirZ))
	fl.WriteString(fmt.Sprintf("#%d = IFCDIRECTION((1., 0., 0.));\n", dirX))

	// 2. 統合済み3D中心線 (IfcPolyline) の生成
	// var ptRefs []string
	// for _, pt := range pathMM {
	// 	id := next()
	// 	fl.WriteString(fmt.Sprintf("#%d = IFCCARTESIANPOINT((%.3f, %.3f, %.3f));\n", id, pt[0], pt[1], pt[2]))
	// 	ptRefs = append(ptRefs, fmt.Sprintf("#%d", id))
	// }
	// polyLineID := next()
	// fl.WriteString(fmt.Sprintf("#%d = IFCPOLYLINE((%s));\n", polyLineID, strings.Join(ptRefs, ", ")))

	// 2. 12本分の円形プロファイル（使い回し用）を事前定義
	const spacer = 35.0 // スペーサー間隔 (30〜40mmの中央値)
	rows := duct.Rows
	cols := duct.Cols1 + duct.Cols2 // 例: 1 + 3 = 4列

	// 各列の半径(mm)配列を作成（1列目: 75.0mm, 2〜4列目: 62.5mm）
	colRadii := make([]float64, cols)
	for c := 0; c < cols; c++ {
		if c < duct.Cols1 {
			colRadii[c] = duct.Diam1 / 2.0 // 150 / 2 = 75.0
		} else {
			colRadii[c] = duct.Diam2 / 2.0 // 125 / 2 = 62.5
		}
	}

	// 各列のX中心座標を計算（管外壁間がすべて spacer=35mm になるように配置）
	colCentersX := make([]float64, cols)
	colCentersX[0] = 0.0
	for c := 1; c < cols; c++ {
		colCentersX[c] = colCentersX[c-1] + colRadii[c-1] + spacer + colRadii[c]
	}
	// 管群全体の横幅の中心を X=0 にシフト
	midX := (colCentersX[0] + colCentersX[cols-1]) / 2.0
	for c := 0; c < cols; c++ {
		colCentersX[c] -= midX
	}

	// 垂直ピッチ（最大管径 + スペーサー = 150 + 35 = 185mm）
	// 垂直方向：最上段の管頂を Y=0 とするため、最大半径分だけ下からスタート
	maxDiam := math.Max(duct.Diam1, duct.Diam2)
	maxRadius := maxDiam / 2.0 // 75.0mm
	pitchY := maxDiam + spacer // 185.0mm

	var circleIDs []int
	for r := 0; r < rows; r++ {
		offsetY := -maxRadius - float64(r)*pitchY
		for c := 0; c < cols; c++ {
			offsetX := colCentersX[c]
			radius := colRadii[c]

			pt2dID := next()
			pos2dID := next()
			circleID := next()

			fl.WriteString(fmt.Sprintf("#%d = IFCCARTESIANPOINT((%.3f, %.3f));\n", pt2dID, offsetX, offsetY))
			fl.WriteString(fmt.Sprintf("#%d = IFCAXIS2PLACEMENT2D(#%d, $);\n", pos2dID, pt2dID))
			fl.WriteString(fmt.Sprintf("#%d = IFCCIRCLEPROFILEDEF(.AREA., $, #%d, %.3f);\n", circleID, pos2dID, radius))
			circleIDs = append(circleIDs, circleID)
		}
	}

	// 5. スタイル（色設定）と形状表現の紐付け
	// styleItemID := next()
	styleAssignID := next()
	surfStyleID := next()
	shadingID := next()
	colorID := next()

	// fl.WriteString(fmt.Sprintf("#%d = IFCSTYLEDITEM(#%d, (#%d), 'MultiDuct Color Style');\n", styleItemID, solidID, styleAssignID))
	fl.WriteString(fmt.Sprintf("#%d = IFCPRESENTATIONSTYLEASSIGNMENT((#%d));\n", styleAssignID, surfStyleID))
	fl.WriteString(fmt.Sprintf("#%d = IFCSURFACESTYLE('Duct Color', .BOTH., (#%d));\n", surfStyleID, shadingID))
	fl.WriteString(fmt.Sprintf("#%d = IFCSURFACESTYLESHADING(#%d);\n", shadingID, colorID))
	// 電力・通信管路を想定したオレンジ系（または既存のzaimate分岐を流用可）
	fl.WriteString(fmt.Sprintf("#%d = IFCCOLOURRGB('Duct Orange', 1.0, 0.55, 0.0);\n", colorID))

	// 押し出し方向（ローカルZ軸方向へ押し出す）
	extDirID := next()
	fl.WriteString(fmt.Sprintf("#%d = IFCDIRECTION((0., 0., 1.));\n", extDirID))

	// 3. パスの各直線スパンごとに12本のソリッドを生成
	var solidRefs []string
	for i := 0; i < len(pathMM)-1; i++ {
		p1 := pathMM[i]
		p2 := pathMM[i+1]

		dx := p2[0] - p1[0]
		dy := p2[1] - p1[1]
		dz := p2[2] - p1[2]
		length := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if length < 1.0 { // 1mm未満の微小区間はスキップ
			continue
		}

		// 進行方向ベクトル（ローカルZ軸）
		zx, zy, zz := dx/length, dy/length, dz/length

		// 断面横方向ベクトル（ローカルX軸：進行方向と世界Z軸(0,0,1)の外積から水平右方向を算出）
		// 進行方向が真上/真下に近い場合のフォールバック
		xx, xy, xz := zy, -zx, 0.0
		xLen := math.Hypot(xx, xy)
		if xLen < 1e-6 {
			xx, xy, xz = 1.0, 0.0, 0.0
		} else {
			xx /= xLen
			xy /= xLen
		}

		spanOriginID := next()
		spanAxisID := next()
		spanDirXID := next()
		spanPlaceID := next()

		fl.WriteString(fmt.Sprintf("#%d = IFCCARTESIANPOINT((%.3f, %.3f, %.3f));\n", spanOriginID, p1[0], p1[1], p1[2]))
		fl.WriteString(fmt.Sprintf("#%d = IFCDIRECTION((%.6f, %.6f, %.6f));\n", spanAxisID, zx, zy, zz))
		fl.WriteString(fmt.Sprintf("#%d = IFCDIRECTION((%.6f, %.6f, %.6f));\n", spanDirXID, xx, xy, xz))
		fl.WriteString(fmt.Sprintf("#%d = IFCAXIS2PLACEMENT3D(#%d, #%d, #%d);\n", spanPlaceID, spanOriginID, spanAxisID, spanDirXID))

		for _, cID := range circleIDs {
			solidID := next()
			styleItemID := next()
			fl.WriteString(fmt.Sprintf("#%d = IFCEXTRUDEDAREASOLID(#%d, #%d, #%d, %.3f);\n", solidID, cID, spanPlaceID, extDirID, length))
			fl.WriteString(fmt.Sprintf("#%d = IFCSTYLEDITEM(#%d, (#%d), $);\n", styleItemID, solidID, styleAssignID))
			solidRefs = append(solidRefs, fmt.Sprintf("#%d", solidID))
		}
	}

	// 4. 形状表現と IfcFlowSegment への紐付け
	shapeRepID := next()
	prodShapeID := next()
	segPlaceID := next()
	segmentID := next()
	fsID := mkuuid()

	fl.WriteString(fmt.Sprintf("#%d = IFCSHAPEREPRESENTATION(#7, 'Body', 'SweptSolid', (%s));\n", shapeRepID, strings.Join(solidRefs, ", ")))
	fl.WriteString(fmt.Sprintf("#%d = IFCPRODUCTDEFINITIONSHAPE($, $, (#%d));\n", prodShapeID, shapeRepID))
	fl.WriteString(fmt.Sprintf("#%d = IFCLOCALPLACEMENT(#%d, #%d);\n", segPlaceID, stlc, p3d))
	fl.WriteString(fmt.Sprintf("#%d = IFCFLOWSEGMENT('%s', #2, '%s', $, $, #%d, #%d, $);\n", segmentID, fsID, duct.Section, segPlaceID, prodShapeID))

	// 5. 空間構造との関連付けとプロパティセット
	relID := next()
	fl.WriteString(fmt.Sprintf("#%d = IFCRELCONTAINEDINSPATIALSTRUCTURE('%s', #2, 'SpatialRel', $, (#%d), #%d);\n", relID, mkuuid(), segmentID, strhs))

	psetID := next()
	prop1 := next()
	prop2 := next()
	prop3 := next()
	prop4 := next()
	relPropID := next()

	fl.WriteString(fmt.Sprintf("#%d = IFCPROPERTYSET('%s', #2, '多条管属性', $, (#%d, #%d, #%d, #%d));\n", psetID, mkuuid(), prop1, prop2, prop3, prop4))
	fl.WriteString(fmt.Sprintf("#%d = IFCPROPERTYSINGLEVALUE('区間', $, IFCLABEL('%s'), $);\n", prop1, duct.Section))
	fl.WriteString(fmt.Sprintf("#%d = IFCPROPERTYSINGLEVALUE('管種1', $, IFCLABEL('%s'), $);\n", prop2, duct.Mate1))
	fl.WriteString(fmt.Sprintf("#%d = IFCPROPERTYSINGLEVALUE('管種2', $, IFCLABEL('%s'), $);\n", prop3, duct.Mate2))
	fl.WriteString(fmt.Sprintf("#%d = IFCPROPERTYSINGLEVALUE('条数構成', $, IFCLABEL('%d段 (%.0fφx%d, %.0fφx%d)'), $);\n", prop4, duct.Rows, duct.Diam1, duct.Cols1, duct.Diam2, duct.Cols2))
	// IFC2x3で要素にプロパティを紐付ける正しいエンティティ (IFCRELDEFINESBYPROPERTIES)
	fl.WriteString(fmt.Sprintf("#%d = IFCRELDEFINESBYPROPERTIES('%s', #2, $, $, (#%d), #%d);\n", relPropID, mkuuid(), segmentID, psetID))

	return strhs, curr
}

func main() {
	// ログファイルを新規作成、追記、書き込み専用、パーミッションは読むだけ
	file, err := os.OpenFile("main.log", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	// ログの出力先を変更
	log.SetOutput(file)

	// creating app with an ID allows fyne to save preferences for the file dialog.
	myApp := app.NewWithID("NGO_SEWER")
	myWindow := myApp.NewWindow("名古屋市下水道３次元化プログラム")

	windowSize := fyne.NewSize(640, 480)
	myWindow.Resize(windowSize)

	myWindow.Show()
	myWindow.SetMaster()

	openf := widget.NewLabel("Select File")
	openf.TextStyle = fyne.TextStyle{Bold: true}
	mkifc := widget.NewLabel("Export File")
	mkifc.TextStyle = fyne.TextStyle{Bold: true}

	fnentry := widget.NewEntry()
	fnentry.SetPlaceHolder("Name of Selected GeoJSON File")

	dname := widget.NewLabel("File description")
	dname.Alignment = fyne.TextAlignCenter
	input1 := widget.NewEntry()
	input1.SetPlaceHolder("Sample Data")
	input1.OnChanged = func(string) {
		input1.SetText(input1.Text)
	}

	name := widget.NewLabel("Sample File")
	name.Alignment = fyne.TextAlignCenter
	input2 := widget.NewEntry()
	input2.SetPlaceHolder("The User")
	input2.OnChanged = func(string) {
		input2.SetText(input2.Text)
	}

	auth := widget.NewLabel("File author")
	auth.Alignment = fyne.TextAlignCenter
	input3 := widget.NewEntry()
	input3.SetPlaceHolder("The author")
	input3.OnChanged = func(string) {
		input3.SetText(input3.Text)
	}

	organ := widget.NewLabel("File organization")
	organ.Alignment = fyne.TextAlignCenter
	input4 := widget.NewEntry()
	input4.SetPlaceHolder("The company")
	input4.OnChanged = func(string) {
		input4.SetText(input4.Text)
	}

	pname := widget.NewLabel("Project name")
	pname.Alignment = fyne.TextAlignCenter
	input5 := widget.NewEntry()
	input5.SetPlaceHolder("Default Project")
	input5.OnChanged = func(string) {
		input5.SetText(input5.Text)
	}

	pdescript := widget.NewLabel("Project description")
	pdescript.Alignment = fyne.TextAlignCenter
	input6 := widget.NewEntry()
	input6.SetPlaceHolder("Description of Default Project")
	input6.OnChanged = func(string) {
		input6.SetText(input6.Text)
	}

	prcs := widget.NewLabel("Plane Rectangular Coordinate System")
	prcs.Alignment = fyne.TextAlignCenter

	var lati [4]int
	var longi [4]int
	var cooridx int
	combo := widget.NewSelect([]string{"1 system", "2 system", "3 system", "4 system", "5 system", "6 system", "7 system", "8 system", "9 system", "10 system", "11 system", "12 system", "13 system", "14 system", "15 system", "16 system", "17 system", "18 system", "19 system"}, func(value string) {
		log.Println("", value)
	})
	combo.OnChanged = func(value string) {
		switch value {
		case "1 system":
			cooridx = 0
		case "2 system":
			cooridx = 1
		case "3 system":
			cooridx = 2
		case "4 system":
			cooridx = 3
		case "5 system":
			cooridx = 4
		case "6 system":
			cooridx = 5
		case "7 system":
			cooridx = 6
		case "8 system":
			cooridx = 7
		case "9 system":
			cooridx = 8
		case "10 system":
			cooridx = 9
		case "11 system":
			cooridx = 10
		case "12 system":
			cooridx = 11
		case "13 system":
			cooridx = 12
		case "14 system":
			cooridx = 13
		case "15 system":
			cooridx = 14
		case "16 system":
			cooridx = 15
		case "17 system":
			cooridx = 16
		case "18 system":
			cooridx = 17
		case "19 system":
			cooridx = 18
		}
	}

	myWindow.SetContent(container.NewVBox(
		openf,
		container.NewVBox(
			container.NewGridWithColumns(
				2, widget.NewButton("OPen File", func() {
					// var fn string
					filedialog := dialog.NewFileOpen(func(file fyne.URIReadCloser, err error) {
						if err != nil {
							log.Println("Error:", err)
							myApp.Quit()
							return
						}
						if file == nil {
							log.Println("No file selected")
							myApp.Quit()
							return
						}

						// pkg.DivideLine(file.URI().Path())
						divegeom(file.URI().Path())
						log.Println("File path: ", file.URI().Path())
						fnentry.SetText(file.URI().Path())
						defer file.Close()
					}, myWindow)
					filedialog.Show()
					filedialog.Resize(windowSize)

					openf.SetText("File is Selected!")
				}), fnentry,
			),
		),

		widget.NewSeparator(),
		mkifc,
		container.NewGridWithColumns(
			2, dname, input1,
		),
		container.NewGridWithColumns(
			2, name, input2,
		),
		container.NewGridWithColumns(
			2, auth, input3,
		),
		container.NewGridWithColumns(
			2, organ, input4,
		),
		container.NewGridWithColumns(
			2, pname, input5,
		),
		container.NewGridWithColumns(
			2, pdescript, input6,
		),
		container.NewGridWithColumns(
			2, prcs, combo,
		),
		container.NewHBox(
			container.NewVBox(
			// combo,
			),
			container.NewVBox(),
		),

		widget.NewButton("Make IFC file", func() {
			// NgoSw3d.ifcというファイル名で書き込み用のファイルを開く
			if f, err := os.Stat("data"); os.IsNotExist(err) || !f.IsDir() {
				os.MkdirAll("data", os.ModePerm)
			} else {
				log.Println("存在します")
			}
			fl, er := os.Create("data/NgoSw3d.ifc")
			if er != nil {
				log.Fatal(er)
			}
			defer fl.Close()

			// HEADERセクションの書き込み
			fl.WriteString("ISO-10303-21;\n")
			fl.WriteString("HEADER;\n")
			f_des := "FILE_DESCRIPTION (('" + input1.Text + "'), '2;1');\n"
			fl.WriteString(f_des)
			tstamp := time2str(time.Now())
			f_nam := "FILE_NAME ('" + input2.Text + "', '" + tstamp + "', ('" + input3.Text + "'), ('" + input4.Text + "'), '', '', '');\n"
			fl.WriteString(f_nam)
			// fl.WriteString("'The name and version of the IFC preprocessor', ")
			// fl.WriteString("'The name of the originating software system', ")
			// fl.WriteString("'The name of the authorizing person');\n")
			fl.WriteString("FILE_SCHEMA (('IFC2x3'));\n")
			fl.WriteString("ENDSEC;\n")
			fl.WriteString("DATA;\n")

			// IfcProjectの出力
			p_id := mkuuid()
			// log.Println("p_id: ", p_id)

			// 現在日時を取得
			dt := time.Now()
			// Unix 時刻を取得
			ut := dt.Unix()
			epoch := strconv.FormatInt(ut, 10)
			// log.Println("epoch: ", epoch)

			proj := "#1 = IFCPROJECT('" + p_id + "', #2, '" + input4.Text + "', '" + input5.Text + "', $, $, $, (#7), #11);\n"
			fl.WriteString(proj)
			ownr := "#2 = IFCOWNERHISTORY(#3, #6, $, .ADDED., $, $, $, " + epoch + ");\n"
			fl.WriteString(ownr)
			fl.WriteString("#3 = IFCPERSONANDORGANIZATION(#4, #5, $);\n")
			fl.WriteString("#4 = IFCPERSON($, '', '', $, $, $, $, $);\n")
			fl.WriteString("#5 = IFCORGANIZATION($, '', '', $, $);\n")
			fl.WriteString("#6 = IFCAPPLICATION(#5, '', '', '');\n")
			fl.WriteString("#7 = IFCGEOMETRICREPRESENTATIONCONTEXT($, 'Model', 3, 1.E-5, #8, #10);\n")
			fl.WriteString("#8 = IFCAXIS2PLACEMENT3D(#9, $, $);\n")
			fl.WriteString("#9 = IFCCARTESIANPOINT((0., 0., 0.));\n")
			fl.WriteString("#10 = IFCDIRECTION((0., 1., 0.));\n")

			// IfcUnitの出力
			fl.WriteString("#11 = IFCUNITASSIGNMENT((#12, #13, #14, #15, #18, #19, #20, #21, #22, #23));\n")
			fl.WriteString("#12 = IFCSIUNIT(*, .LENGTHUNIT., .MILLI., .METRE.);\n")
			fl.WriteString("#13 = IFCSIUNIT(*, .AREAUNIT., $, .SQUARE_METRE.);\n")
			fl.WriteString("#14 = IFCSIUNIT(*, .VOLUMEUNIT., $, .CUBIC_METRE.);\n")
			fl.WriteString("#15 = IFCCONVERSIONBASEDUNIT(#16, .PLANEANGLEUNIT., 'DEGREE', #17);\n")
			fl.WriteString("#16 = IFCDIMENSIONALEXPONENTS(0, 0, 0, 0, 0, 0, 0);\n")
			fl.WriteString("#17 = IFCMEASUREWITHUNIT(IFCPLANEANGLEMEASURE(1.745E-2), #18);\n")
			fl.WriteString("#18 = IFCSIUNIT(*, .PLANEANGLEUNIT., $, .RADIAN.);\n")
			fl.WriteString("#19 = IFCSIUNIT(*, .SOLIDANGLEUNIT., $, .STERADIAN.);\n")
			fl.WriteString("#20 = IFCSIUNIT(*, .MASSUNIT., $, .GRAM.);\n")
			fl.WriteString("#21 = IFCSIUNIT(*, .TIMEUNIT., $, .SECOND.);\n")
			fl.WriteString("#22 = IFCSIUNIT(*, .THERMODYNAMICTEMPERATUREUNIT., $, .DEGREE_CELSIUS.);\n")
			fl.WriteString("#23 = IFCSIUNIT(*, .LUMINOUSINTENSITYUNIT., $, .LUMEN.);\n")

			// IfcSiteの出力
			lati, longi = pkg.LatiLongi(cooridx)
			// log.Println("lati: ", lati)
			// log.Println("longi: ", longi)

			s_id := mkuuid()
			latistr := tude2str(lati)
			longistr := tude2str(longi)
			site := "#24 = IFCSITE('" + s_id + "', #2, 'Default Site', 'Description of Default Site', $, #25, $, $, .ELEMENT., (" + latistr + "), (" + longistr + "), 10., $, $);\n"
			fl.WriteString(site)
			fl.WriteString("#25 = IFCLOCALPLACEMENT($, #26);\n")
			fl.WriteString("#26 = IFCAXIS2PLACEMENT3D(#27, #28, #29);\n")
			fl.WriteString("#27 = IFCCARTESIANPOINT((0., 0., 0.));\n")
			fl.WriteString("#28 = IFCDIRECTION((0., 0., 1.));\n")
			fl.WriteString("#29 = IFCDIRECTION((1., 0., 0.));\n")

			// IfcBuildingの出力
			b_id := mkuuid()
			build := "#30 = IFCBUILDING('" + b_id + "', #2, '', $, $, #31, $, '', .ELEMENT., $, $, $);\n"
			fl.WriteString(build)
			fl.WriteString("#31 = IFCLOCALPLACEMENT(#25, #32);\n")
			fl.WriteString("#32 = IFCAXIS2PLACEMENT3D(#33, #34, #35);\n")
			fl.WriteString("#33 = IFCCARTESIANPOINT((0., 0., 0.));\n")
			fl.WriteString("#34 = IFCDIRECTION((0., 0., 1.));\n")
			fl.WriteString("#35 = IFCDIRECTION((1., 0., 0.));\n")

			// 管路のIfcデータの行番号の初期値の設定
			hash := 100
			// IfcBuildingStoreyの行番号を格納するスライスの定義
			var stary []string
			// ファイル全体の基準標高（最初は0.0、有効な標高1が見つかり次第更新）
			globalBaseElv := 0.0

			// 管路のファイルを開く
			fp, er := os.Open("data/pipe_list.txt")
			if er != nil {
				log.Fatal(er)
			}
			defer fp.Close()

			// // 管路のデータを１行ずつ読み込んで処理する
			// 1パス目または逐次読み込みで基準標高を確定させる場合
			var ducts []pkg.DuctData
			scanner := bufio.NewScanner(fp)
			// 1行最大10MBまで読み込めるようにバッファを拡張
			scanner.Buffer(make([]byte, 1024*1024), 10*1024*1024)
			for scanner.Scan() {
				// ここで一行ずつ処理
				// 右端の「,」を削除，「,」がない行末でもエラーにならない
				jstr := strings.TrimRight(scanner.Text(), ",")
				duct := pkg.ParseDuctJSON(jstr)
				if !duct.Valid || len(duct.Coords) < 2 {
					continue // 属性がnullの区間はスキップ
				}
				if duct.BaseElv != nil && globalBaseElv == 0.0 {
					globalBaseElv = *duct.BaseElv
				}
				ducts = append(ducts, duct)
			}
			if err := scanner.Err(); err != nil {
				log.Printf("管路データの読み込みエラー: %v", err)
			}

			// 2パス目：確定した基準標高を使って各管路のIFCを生成
			// 各管路のIFC生成
			for _, duct := range ducts {
				if duct.BaseElv != nil {
					globalBaseElv = *duct.BaseElv // 区間ごとに異なる標高1があれば最新値に更新
				}

				totalPlanLen := 0.0
				for i := 1; i < len(duct.Coords); i++ {
					totalPlanLen += distVerts(duct.Coords[i-1][0], duct.Coords[i-1][1], duct.Coords[i][0], duct.Coords[i][1])
				}

				zProfiles := buildZProfiles(duct, globalBaseElv, totalPlanLen)
				pathMM := merge3DPathMM(duct.Coords, zProfiles)

				strhs, hsend := mkIfcMultiDuct(fl, duct, hash, pathMM)
				hash = hsend
				stary = append(stary, "#"+strconv.Itoa(strhs))
			}

			// IfcRelAggregatesの出力
			// IFCBUILDINGSTOREYの行番号を列記
			rel1_id := mkuuid()
			starytxt := strings.Join(stary, ", ")
			relag_1 := "#" + strconv.Itoa(hash+1) + " = IFCRELAGGREGATES('" + rel1_id + "', #2, '', '', #30, (" + starytxt + "));\n"
			fl.WriteString(relag_1)
			// IFCBUILDINGの行番号を列記
			rel2_id := mkuuid()
			relag_2 := "#" + strconv.Itoa(hash+2) + " = IFCRELAGGREGATES('" + rel2_id + "', #2, '', '', #24, (#30));\n"
			fl.WriteString(relag_2)
			// IFCSITEの行番号を列記
			rel3_id := mkuuid()
			relag_3 := "#" + strconv.Itoa(hash+3) + " = IFCRELAGGREGATES('" + rel3_id + "', #2, '', '', #1, (#24));\n"
			fl.WriteString(relag_3)

			// FOOTERセクションの書き込み
			fl.WriteString("ENDSEC;\n")
			fl.WriteString("END-10303-21;\n")
		}),
	))

	myApp.Run()
}
