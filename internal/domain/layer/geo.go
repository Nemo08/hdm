package layer

import (
	"encoding/json"
	"math"
)

const minRingArea = 1e-12

func geoErr(msg string) error {
	return wrapErr(ErrInvalidGeometry, msg)
}

func validateGeoJSON(g *GeoJSON) []error {
	if g == nil || g.Type == "" {
		return []error{geoErr("отсутствует тип GeoJSON")}
	}
	switch g.Type {
	case GeoPoint:
		return errSlice(validatePosition(g.Coordinates))
	case GeoLineString:
		return errSlice(validateLineString(g.Coordinates))
	case GeoPolygon:
		return errSlice(validatePolygon(g.Coordinates))
	case GeoMultiPoint:
		return errSlice(validateMultiPoint(g.Coordinates))
	case GeoMultiLineString:
		return errSlice(validateMultiLineString(g.Coordinates))
	case GeoMultiPolygon:
		return errSlice(validateMultiPolygon(g.Coordinates))
	case GeoGeometryCollection:
		return validateGeometryCollection(g)
	default:
		return []error{geoErr("неизвестный тип GeoJSON: " + g.Type)}
	}
}

func errSlice(err error) []error {
	if err == nil {
		return nil
	}
	return []error{err}
}

func validateGeometryCollection(g *GeoJSON) []error {
	if len(g.Geometries) == 0 {
		return []error{geoErr("GeometryCollection не может быть пустым")}
	}
	var errs []error
	for i := range g.Geometries {
		errs = append(errs, validateGeoJSON(&g.Geometries[i])...)
	}
	return errs
}

func unmarshalCoords[T any](raw json.RawMessage, msg string) (T, error) {
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, geoErr(msg)
	}
	return out, nil
}

func validateCoordinate(pos []float64) error {
	if len(pos) < 2 {
		return geoErr("позиция требует минимум [lon, lat]")
	}
	lon, lat := pos[0], pos[1]
	if math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
		return geoErr("lon вне [-180, 180]")
	}
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return geoErr("lat вне [-90, 90]")
	}
	return nil
}

func validateCoordinates(positions [][]float64) error {
	if len(positions) == 0 {
		return geoErr("пустой массив координат")
	}
	for _, pos := range positions {
		if err := validateCoordinate(pos); err != nil {
			return err
		}
	}
	return nil
}

func positionsEqual(a, b []float64) bool {
	return len(a) >= 2 && len(b) >= 2 && a[0] == b[0] && a[1] == b[1]
}

func ringArea(ring [][]float64) float64 {
	var sum float64
	for i := 0; i < len(ring)-1; i++ {
		sum += ring[i][0]*ring[i+1][1] - ring[i+1][0]*ring[i][1]
	}
	return math.Abs(sum) / 2
}

func validateRing(ring [][]float64) error {
	if len(ring) < 4 {
		return geoErr("кольцо Polygon требует минимум 4 позиции")
	}
	if !positionsEqual(ring[0], ring[len(ring)-1]) {
		return geoErr("кольцо Polygon не замкнуто")
	}
	distinct := make([][]float64, 0, len(ring)-1)
	for i := 0; i < len(ring)-1; i++ {
		unique := true
		for _, d := range distinct {
			if positionsEqual(ring[i], d) {
				unique = false
				break
			}
		}
		if unique {
			distinct = append(distinct, ring[i])
		}
	}
	if len(distinct) < 3 {
		return geoErr("кольцо Polygon вырождено: менее 3 различных позиций")
	}
	if ringArea(ring) < minRingArea {
		return geoErr("кольцо Polygon вырождено: нулевая площадь")
	}
	return nil
}

func validatePosition(raw json.RawMessage) error {
	pos, err := unmarshalCoords[[]float64](raw, "позиция не является массивом координат")
	if err != nil {
		return err
	}
	return validateCoordinate(pos)
}

func validateLineString(raw json.RawMessage) error {
	positions, err := unmarshalCoords[[][]float64](raw, "координаты не являются массивом позиций")
	if err != nil {
		return err
	}
	if err := validateCoordinates(positions); err != nil {
		return err
	}
	if len(positions) < 2 {
		return geoErr("LineString требует минимум 2 позиции")
	}
	return nil
}

func validatePolygon(raw json.RawMessage) error {
	rings, err := unmarshalCoords[[][][]float64](raw, "координаты Polygon не являются массивом колец")
	if err != nil {
		return err
	}
	if len(rings) == 0 {
		return geoErr("Polygon не может быть пустым")
	}
	for _, ring := range rings {
		if err := validateCoordinates(ring); err != nil {
			return err
		}
		if err := validateRing(ring); err != nil {
			return err
		}
	}
	return nil
}

func validateMultiPoint(raw json.RawMessage) error {
	positions, err := unmarshalCoords[[][]float64](raw, "координаты не являются массивом позиций")
	if err != nil {
		return err
	}
	return validateCoordinates(positions)
}

func validateMultiLineString(raw json.RawMessage) error {
	lines, err := unmarshalCoords[[][][]float64](raw, "координаты MultiLineString не являются массивом линий")
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return geoErr("MultiLineString не может быть пустым")
	}
	for _, line := range lines {
		if err := validateCoordinates(line); err != nil {
			return err
		}
		if len(line) < 2 {
			return geoErr("LineString внутри MultiLineString требует минимум 2 позиции")
		}
	}
	return nil
}

func validateMultiPolygon(raw json.RawMessage) error {
	polygons, err := unmarshalCoords[[][][][]float64](raw, "координаты MultiPolygon не являются массивом полигонов")
	if err != nil {
		return err
	}
	if len(polygons) == 0 {
		return geoErr("MultiPolygon не может быть пустым")
	}
	for _, rings := range polygons {
		if len(rings) == 0 {
			return geoErr("Polygon внутри MultiPolygon не может быть пустым")
		}
		for _, ring := range rings {
			if err := validateCoordinates(ring); err != nil {
				return err
			}
			if err := validateRing(ring); err != nil {
				return err
			}
		}
	}
	return nil
}
