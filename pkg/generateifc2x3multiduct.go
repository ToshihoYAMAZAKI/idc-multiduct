package pkg

import (
	"fmt"
	"os"
	"strings"
)

type Point3D struct {
	X, Y, Z float64
}

// GenerateIFC2x3MultiDuct は3D中心線から4列×3段の多条管IFC2x3ファイルを生成する
func GenerateIFC2x3MultiDuct(filename string, path []Point3D, radius, pitchX, pitchY float64, cols, rows int) error {
	var sb strings.Builder
	id := 1
	nextID := func() int {
		curr := id
		id++
		return curr
	}

	// STEPヘッダー
	sb.WriteString("ISO-10303-21;\nHEADER;\n")
	sb.WriteString("FILE_DESCRIPTION(('ViewDefinition [CoordinationView]'),'2;1');\n")
	sb.WriteString("FILE_NAME('multiduct.ifc','2026-12-10T17:00:00',(''),(''),'GoIFC','GoIFC','');\n")
	sb.WriteString("FILE_SCHEMA(('IFC2X3'));\nENDSEC;\nDATA;\n")

	// 1. 基本座標系と単位（メートル）
	originID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCCARTESIANPOINT((0.,0.,0.));\n", originID))
	dirZID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCDIRECTION((0.,0.,1.));\n", dirZID))
	dirXID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCDIRECTION((1.,0.,0.));\n", dirXID))
	axis3DID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCAXIS2PLACEMENT3D(#%d,#%d,#%d);\n", axis3DID, originID, dirZID, dirXID))

	// プロジェクト・コンテキスト・単位設定（省略せず最小限で記述）
	unitLenID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCSIUNIT(*,.LENGTHUNIT.,$,.METRE.);\n", unitLenID))
	unitAssignID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCUNITASSIGNMENT((#%d));\n", unitAssignID, unitLenID))
	contextID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCGEOMETRICREPRESENTATIONCONTEXT($,'Model',3,1.E-05,#%d,$);\n", contextID, axis3DID))
	projectID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCPROJECT('0001',$,'MultiDuctProject',$,$,$,$,(#%d),#%d);\n", projectID, contextID, unitAssignID))

	// 2. 基準3Dパス（IfcPolyline）の生成
	var ptRefs []string
	for _, p := range path {
		pID := nextID()
		sb.WriteString(fmt.Sprintf("#%d=IFCCARTESIANPOINT((%.6f,%.6f,%.6f));\n", pID, p.X, p.Y, p.Z))
		ptRefs = append(ptRefs, fmt.Sprintf("#%d", pID))
	}
	polylineID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCPOLYLINE((%s));\n", polylineID, strings.Join(ptRefs, ",")))

	// 3. 4列×3段の複合断面（IfcCompositeProfileDef）の生成
	var profileRefs []string
	startX := -float64(cols-1) * pitchX / 2.0
	startY := -float64(rows-1) * pitchY / 2.0

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			offsetX := startX + float64(c)*pitchX
			offsetY := startY + float64(r)*pitchY

			pt2dID := nextID()
			sb.WriteString(fmt.Sprintf("#%d=IFCCARTESIANPOINT((%.6f,%.6f));\n", pt2dID, offsetX, offsetY))
			pos2dID := nextID()
			sb.WriteString(fmt.Sprintf("#%d=IFCAXIS2PLACEMENT2D(#%d,$);\n", pos2dID, pt2dID))
			circleID := nextID()
			sb.WriteString(fmt.Sprintf("#%d=IFCCIRCLEPROFILEDEF(.AREA.,$,#%d,%.6f);\n", circleID, pos2dID, radius))
			profileRefs = append(profileRefs, fmt.Sprintf("#%d", circleID))
		}
	}

	compProfileID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCCOMPOSITEPROFILEDEF(.AREA.,'4x3_Ducts',(%s),$);\n", compProfileID, strings.Join(profileRefs, ",")))

	// 4. スイープ基準面（水平面: IfcPlane）とスイープソリッド（IfcSurfaceCurveSweptAreaSolid）
	refPlainID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCPLANE(#%d);\n", refPlainID, axis3DID))

	solidID := nextID()
	// SweptArea, Position, Directrix, StartParam, EndParam, ReferenceSurface
	sb.WriteString(fmt.Sprintf("#%d=IFCSURFACECURVESWEPTAREASOLID(#%d,#%d,#%d,$,$,#%d);\n", solidID, compProfileID, axis3DID, polylineID, refPlainID))

	// 5. 形状表現と IfcFlowSegment への紐付け
	shapeRepID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCSHAPEREPRESENTATION(#%d,'Body','SweptSolid',(#%d));\n", shapeRepID, contextID, solidID))
	prodShapeID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCPRODUCTDEFINITIONSHAPE($,$,(#%d));\n", prodShapeID, shapeRepID))

	localPlaceID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCLOCALPLACEMENT($,#%d);\n", localPlaceID, axis3DID))

	segmentID := nextID()
	sb.WriteString(fmt.Sprintf("#%d=IFCFLOWSEGMENT('0002',$,'Underground_MultiDuct_4x3',$,$,#%d,#%d,$);\n", segmentID, localPlaceID, prodShapeID))

	sb.WriteString("ENDSEC;\nEND-ISO-10303-21;\n")

	return os.WriteFile(filename, []byte(sb.String()), 0644)
}

func main() {
	path := []Point3D{
		{X: 0, Y: 0, Z: -1.0},
		{X: 5, Y: 0, Z: -1.5},
		{X: 10, Y: 0, Z: -1.5},
		{X: 10, Y: 15, Z: -1.5},
		{X: 10, Y: 20, Z: -1.0},
	}
	// 管半径0.075m (φ150), 横ピッチ0.20m, 縦ピッチ0.20m, 4列×3段
	err := GenerateIFC2x3MultiDuct("multiduct_2x3.ifc", path, 0.075, 0.20, 0.20, 4, 3)
	if err != nil {
		panic(err)
	}
	fmt.Println("IFC2x3 MultiDuct file generated: multiduct_2x3.ifc")
}
