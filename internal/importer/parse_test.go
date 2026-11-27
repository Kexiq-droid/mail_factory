package importer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
)

func TestParseXLSXAndDetectHeaders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "contacts.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetCellValue("Sheet1", "A1", "Служебная строка")
	_ = f.SetCellValue("Sheet1", "A2", "Email")
	_ = f.SetCellValue("Sheet1", "B2", "Имя")
	_ = f.SetCellValue("Sheet1", "C2", "Компания")
	_ = f.SetCellValue("Sheet1", "D2", "Код клиента")
	_ = f.SetCellValue("Sheet1", "A3", "client@example.ru")
	_ = f.SetCellValue("Sheet1", "B3", "Иван")
	_ = f.SetCellValue("Sheet1", "C3", "ООО Ромашка")
	_ = f.SetCellValue("Sheet1", "D3", "A-17")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	data, err := Parse(path, "contacts.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Sheets) != 1 {
		t.Fatalf("expected one sheet, got %d", len(data.Sheets))
	}
	preview := PreviewSheet(data.Sheets[0])
	if preview.Header != 1 {
		t.Fatalf("expected header row 1, got %d", preview.Header)
	}
	if preview.Mapping["email"] != "Email" {
		t.Fatalf("email mapping = %q", preview.Mapping["email"])
	}
	if preview.Mapping["first_name"] != "Имя" || preview.Mapping["company_name"] != "Компания" {
		t.Fatalf("unexpected mapping: %#v", preview.Mapping)
	}
	if preview.Total != 1 || len(preview.Rows) != 1 {
		t.Fatalf("unexpected preview size: %+v", preview)
	}
	records, _ := BuildRecords(data.Sheets[0], preview.Header, preview.Mapping)
	if len(records) != 1 || records[0]["email"] != "client@example.ru" {
		t.Fatalf("unexpected records: %#v", records)
	}
}

func TestParseWindows1251CSV(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "contacts.csv")
	encoded, err := charmap.Windows1251.NewEncoder().Bytes([]byte("Email;Имя;Компания\nclient@example.ru;Иван;Ромашка\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := Parse(path, "contacts.csv")
	if err != nil {
		t.Fatal(err)
	}
	preview := PreviewSheet(data.Sheets[0])
	if preview.Mapping["email"] != "Email" || preview.Mapping["first_name"] != "Имя" {
		t.Fatalf("unexpected mapping: %#v", preview.Mapping)
	}
	if preview.Total != 1 {
		t.Fatalf("expected one row, got %d", preview.Total)
	}
}
