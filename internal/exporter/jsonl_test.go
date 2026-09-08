package exporter

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"testing"

	"github.com/lsg551/matricula-online/types"
)

var mock1 = types.Parish{
	Metadata: types.ParishMetadata{
		Name:            "Asselborn",
		Description:     "Short Description.\nSomething.",
		Diocese:         "Diözesanarchiv Luxemburg / Archives diocésaines Luxembourg",
		Country:         "Luxemburg/Luxembourg",
		URL:             "https://data.matricula-online.eu/en/LU/luxemburg/asselborn/",
		IsReferenceOnly: false,
	},
	Coordinates: &types.Coordinates{
		Latitude:  5.974249999999993,
		Longitude: 50.09623999999999,
	},
	// ExternalReference: "",
	ChurchRegisters: []types.ChurchRegister{
		{
			URL:        "https://data.matricula-online.eu/en/LU/luxemburg/asselborn/KB-01/",
			Notes:      "",
			ArchivalID: "KB-01",
			Type:       "Sterbefälle - Taufen - 1782 - 1796",
			Date:       "1782 - 1796",
		},
		{
			URL:        "https://data.matricula-online.eu/en/LU/luxemburg/asselborn/KB-02/",
			Notes:      "n/a",
			ArchivalID: "KB-02",
			Type:       "Firmungen - Heiraten - Sterbefälle - Taufen - 1796 - 1829",
			Date:       "1796 - 1829",
		},
	},
}

var mock2 = types.Parish{
	Metadata: types.ParishMetadata{
		Name:            "Duisburg-Hochfeld, St. Bonifatius",
		Description:     "Another short description.\nSomething else.",
		Diocese:         "Essen, r.k. Bistum",
		Country:         "Deutschland",
		URL:             "https://data.matricula-online.eu/en/deutschland/essen/BE-HFStB/",
		IsReferenceOnly: true,
	},
	Coordinates: &types.Coordinates{
		Latitude:  6.7536004669342,
		Longitude: 51.41393679999993,
	},
	ExternalReference: "https://netx.bistum-essen.de/portals/kirchenbuecher/#category/2309",
	ChurchRegisters:   []types.ChurchRegister{},
}

// mock1 and mock2 exported as JSON Lines
var posTest = `{"parish":{"name":"Asselborn","description":"Short Description.\nSomething.","diocese":"Diözesanarchiv Luxemburg / Archives diocésaines Luxembourg","country":"Luxemburg/Luxembourg","url":"https://data.matricula-online.eu/en/LU/luxemburg/asselborn/","reference_only":false},"coordinates":{"latitude":5.974249999999993,"longitude":50.09623999999999},"external_reference":"","church_registers":[{"url":"https://data.matricula-online.eu/en/LU/luxemburg/asselborn/KB-01/","notes":"","archival_id":"KB-01","type":"Sterbefälle - Taufen - 1782 - 1796","date":"1782 - 1796"},{"url":"https://data.matricula-online.eu/en/LU/luxemburg/asselborn/KB-02/","notes":"n/a","archival_id":"KB-02","type":"Firmungen - Heiraten - Sterbefälle - Taufen - 1796 - 1829","date":"1796 - 1829"}]}
{"parish":{"name":"Duisburg-Hochfeld, St. Bonifatius","description":"Another short description.\nSomething else.","diocese":"Essen, r.k. Bistum","country":"Deutschland","url":"https://data.matricula-online.eu/en/deutschland/essen/BE-HFStB/","reference_only":true},"coordinates":{"latitude":6.7536004669342,"longitude":51.41393679999993},"external_reference":"https://netx.bistum-essen.de/portals/kirchenbuecher/#category/2309","church_registers":[]}`

func TestJSONLines(t *testing.T) {
	t.Parallel()
	// Validate that JSONL output can be read line-by-line even when JSON strings
	// contain escaped "\n" sequences. The json.Encoder escapes newlines inside
	// strings, so actual line breaks only separate records — safe to split on '\n'.

	var (
		mock = []types.Parish{mock1, mock2}
		buf  bytes.Buffer
		w    io.Writer = &buf
	)

	enc := JSONLines{}
	if err := enc.Export(w, mock); err != nil {
		t.Fatalf("export failed: %v", err)
	}

	// Approach 1: split by real newlines using a Scanner,
	// lines might be long, so increase the buffer size
	scanner := bufio.NewScanner(bytes.NewReader(buf.Bytes()))
	b := make([]byte, 0, 1024*1024)
	scanner.Buffer(b, 10*1024*1024)

	var got []types.Parish
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue // skip empty lines if any
		}
		var p types.Parish
		if err := json.Unmarshal(line, &p); err != nil {
			t.Fatalf("line is not valid JSON: %v\nline: %s", err, string(line))
		}
		got = append(got, p)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scanner error: %v", err)
	}

	if !reflect.DeepEqual(got, mock) {
		t.Fatalf("decoded lines do not match\nexpected: %+v\n     got: %+v", mock, got)
	}

	// Approach 2 (optional): decode sequential JSON values from the stream without
	// splitting lines. This also works for JSONL since each object is a valid
	// top-level JSON value separated by whitespace (newlines).
	// I.e., test that Go's JSON encoding works with JSONL format too.
	dec := json.NewDecoder(bytes.NewReader(buf.Bytes()))
	var got2 []types.Parish
	for {
		var p types.Parish
		if err := dec.Decode(&p); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("json decode failed: %v", err)
		}
		got2 = append(got2, p)
	}
	if !reflect.DeepEqual(got2, mock) {
		t.Fatalf("stream decoded values do not match\nexpected: %+v\n     got: %+v", mock, got2)
	}
}
