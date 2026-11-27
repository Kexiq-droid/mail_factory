package importer

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/extrame/xls"
	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

const MaxRows = 20000

type Sheet struct {
	Name string     `json:"name"`
	Rows [][]string `json:"-"`
}

type FileData struct {
	Type   string
	Sheets []Sheet
}

type SheetPreview struct {
	Name    string            `json:"name"`
	Columns []string          `json:"columns"`
	Rows    [][]string        `json:"rows"`
	Total   int               `json:"total"`
	Header  int               `json:"header_row"`
	Mapping map[string]string `json:"suggested_mapping"`
}

func Parse(path, filename string) (*FileData, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > 25<<20 {
		return nil, errors.New("файл больше 25 МБ")
	}
	switch ext {
	case ".xlsx":
		if err := checkXLSXZip(path); err != nil {
			return nil, err
		}
		return parseXLSX(path)
	case ".xls":
		return parseXLS(path)
	case ".csv", ".txt":
		return parseCSV(path)
	default:
		return nil, errors.New("поддерживаются только XLSX, XLS и CSV")
	}
}

func checkXLSXZip(path string) error {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return fmt.Errorf("не удалось открыть XLSX: %w", err)
	}
	defer f.Close()
	return nil
}

func parseXLSX(path string) (*FileData, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("повреждённый XLSX: %w", err)
	}
	defer f.Close()
	names := f.GetSheetList()
	if len(names) > 100 {
		return nil, errors.New("слишком много листов")
	}
	out := &FileData{Type: "xlsx"}
	for _, name := range names {
		rows, err := f.GetRows(name)
		if err != nil {
			return nil, fmt.Errorf("лист %s: %w", name, err)
		}
		if len(rows) > MaxRows {
			rows = rows[:MaxRows]
		}
		out.Sheets = append(out.Sheets, Sheet{Name: name, Rows: compactRows(rows)})
	}
	return out, nil
}

func parseXLS(path string) (*FileData, error) {
	wb, err := xls.Open(path, "utf-8")
	if err != nil {
		return nil, fmt.Errorf("повреждённый XLS: %w", err)
	}
	if wb.NumSheets() > 100 {
		return nil, errors.New("слишком много листов")
	}
	out := &FileData{Type: "xls"}
	for i := 0; i < wb.NumSheets(); i++ {
		sheet := wb.GetSheet(i)
		if sheet == nil {
			continue
		}
		rows := make([][]string, 0)
		last := int(sheet.MaxRow)
		if last > MaxRows {
			last = MaxRows
		}
		for r := 0; r <= last; r++ {
			row := sheet.Row(r)
			if row == nil {
				rows = append(rows, nil)
				continue
			}
			first, lastCol := row.FirstCol(), row.LastCol()
			cells := make([]string, 0, lastCol-first+1)
			for c := first; c <= lastCol; c++ {
				cells = append(cells, strings.TrimSpace(row.Col(c)))
			}
			rows = append(rows, cells)
		}
		out.Sheets = append(out.Sheets, Sheet{Name: sheet.Name, Rows: compactRows(rows)})
	}
	return out, nil
}

func parseCSV(path string) (*FileData, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text, err := decodeCSV(raw)
	if err != nil {
		return nil, err
	}
	if len(text) > 50<<20 {
		return nil, errors.New("CSV слишком велик после декодирования")
	}
	delimiter := detectDelimiter(text)
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	rows := make([][]string, 0)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ошибка CSV: %w", err)
		}
		for i := range record {
			record[i] = strings.TrimSpace(record[i])
		}
		rows = append(rows, record)
		if len(rows) >= MaxRows {
			break
		}
	}
	return &FileData{Type: "csv", Sheets: []Sheet{{Name: "CSV", Rows: compactRows(rows)}}}, nil
}

func decodeCSV(raw []byte) (string, error) {
	switch {
	case bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}):
		return string(raw[3:]), nil
	case bytes.HasPrefix(raw, []byte{0xFF, 0xFE}):
		return decodeUTF16(raw[2:], false)
	case bytes.HasPrefix(raw, []byte{0xFE, 0xFF}):
		return decodeUTF16(raw[2:], true)
	}
	if utf8.Valid(raw) {
		return string(raw), nil
	}
	decoded, _, err := transform.Bytes(charmap.Windows1251.NewDecoder(), raw)
	if err != nil {
		return "", errors.New("не удалось определить кодировку CSV (ожидается UTF-8, UTF-16 или Windows-1251)")
	}
	return string(decoded), nil
}

func decodeUTF16(raw []byte, bigEndian bool) (string, error) {
	if len(raw)%2 != 0 {
		return "", errors.New("некорректный UTF-16")
	}
	units := make([]uint16, len(raw)/2)
	for i := 0; i < len(units); i++ {
		if bigEndian {
			units[i] = uint16(raw[i*2])<<8 | uint16(raw[i*2+1])
		} else {
			units[i] = uint16(raw[i*2]) | uint16(raw[i*2+1])<<8
		}
	}
	return string(utf16.Decode(units)), nil
}

func detectDelimiter(text string) rune {
	sample := text
	if idx := strings.IndexByte(text, '\n'); idx > 0 {
		sample = text[:idx]
	}
	if len(sample) > 4000 {
		sample = sample[:4000]
	}
	best, bestCount := ';', 0
	for _, candidate := range []rune{';', ',', '\t'} {
		count := strings.Count(sample, string(candidate))
		if count > bestCount {
			best, bestCount = candidate, count
		}
	}
	return best
}

func compactRows(rows [][]string) [][]string {
	last := len(rows) - 1
	for last >= 0 {
		nonEmpty := false
		for _, cell := range rows[last] {
			if strings.TrimSpace(cell) != "" {
				nonEmpty = true
				break
			}
		}
		if nonEmpty {
			break
		}
		last--
	}
	if last < 0 {
		return nil
	}
	return rows[:last+1]
}

var fieldAliases = map[string][]string{
	"email":        {"email", "e-mail", "mail", "почта", "email address", "электронная почта", "адрес электронной почты", "рабочий email"},
	"first_name":   {"first name", "firstname", "имя", "имя контакта", "контактное лицо имя"},
	"last_name":    {"last name", "lastname", "surname", "фамилия", "фамилия контакта"},
	"middle_name":  {"middle name", "отчество"},
	"position":     {"position", "title", "job title", "должность", "позиция"},
	"company_name": {"company", "company name", "organization", "organisation", "компания", "название компании", "организация"},
	"company_inn":  {"inn", "инн", "company inn", "инн компании"},
	"industry":     {"industry", "сфера", "отрасль", "сфера деятельности"},
	"website":      {"website", "site", "url", "сайт", "веб-сайт", "домен"},
	"city":         {"city", "город"},
	"country":      {"country", "страна"},
	"phone":        {"phone", "телефон", "mobile", "мобильный"},
	"source":       {"source", "источник", "канал"},
	"notes":        {"notes", "comment", "comments", "комментарий", "заметки", "примечание"},
	"tags":         {"tags", "теги", "метки"},
}

func NormalizeHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer("ё", "е", "_", " ", "-", " ", ".", " ", "(", " ", ")", " ", "/", " ")
	s = replacer.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func detectHeader(rows [][]string) (int, []string, map[string]string) {
	bestRow, bestScore := -1, 0
	bestHeaders := []string{}
	bestMapping := map[string]string{}
	for i := 0; i < len(rows) && i < 20; i++ {
		row := rows[i]
		headers := make([]string, len(row))
		for j, cell := range row {
			headers[j] = strings.TrimSpace(cell)
		}
		mapping := map[string]string{}
		score := 0
		for field, aliases := range fieldAliases {
			for _, header := range headers {
				normalized := NormalizeHeader(header)
				if normalized == "" {
					continue
				}
				for _, alias := range aliases {
					if normalized == NormalizeHeader(alias) {
						if _, exists := mapping[field]; !exists {
							mapping[field] = header
							score += 2
							if field == "email" {
								score += 3
							}
							break
						}
					}
				}
				if _, ok := mapping[field]; ok {
					break
				}
				if strings.Contains(normalized, NormalizeHeader(aliases[0])) && len(normalized) > 2 {
					if _, exists := mapping[field]; !exists {
						mapping[field] = header
						score++
					}
				}
			}
		}
		if score > bestScore {
			bestRow, bestScore, bestHeaders, bestMapping = i, score, headers, mapping
		}
	}
	if bestRow < 0 {
		return 0, headersOf(rows, 0), map[string]string{}
	}
	return bestRow, bestHeaders, bestMapping
}

func headersOf(rows [][]string, index int) []string {
	if index < 0 || index >= len(rows) {
		return nil
	}
	out := make([]string, len(rows[index]))
	copy(out, rows[index])
	return out
}

func PreviewSheet(sheet Sheet) SheetPreview {
	headerRow, headers, mapping := detectHeader(sheet.Rows)
	rows := make([][]string, 0)
	start := headerRow + 1
	for i := start; i < len(sheet.Rows) && len(rows) < 12; i++ {
		row := make([]string, len(headers))
		for j := range headers {
			if j < len(sheet.Rows[i]) {
				row[j] = sheet.Rows[i][j]
			}
		}
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		rows = append(rows, row)
	}
	return SheetPreview{
		Name: sheet.Name, Columns: headers, Rows: rows, Total: max(0, len(sheet.Rows)-start),
		Header: headerRow, Mapping: mapping,
	}
}

func BuildRecords(sheet Sheet, headerRow int, mapping map[string]string) ([]map[string]string, []string) {
	headers := headersOf(sheet.Rows, headerRow)
	index := map[string]int{}
	for i, header := range headers {
		index[header] = i
	}
	out := make([]map[string]string, 0)
	for i := headerRow + 1; i < len(sheet.Rows); i++ {
		row := sheet.Rows[i]
		record := map[string]string{}
		empty := true
		for field, header := range mapping {
			col, ok := index[header]
			if !ok || col >= len(row) {
				continue
			}
			value := strings.TrimSpace(row[col])
			if value != "" {
				empty = false
			}
			record[field] = value
		}
		if !empty {
			out = append(out, record)
		}
	}
	return out, headers
}

func SuggestedCustomFields(mapping map[string]string, headers []string) []string {
	used := map[string]bool{}
	for field := range mapping {
		used[field] = true
	}
	out := []string{}
	for _, header := range headers {
		if strings.TrimSpace(header) == "" {
			continue
		}
		if _, ok := mapping[header]; ok {
			continue
		}
		if mappingHasHeader(mapping, header) {
			continue
		}
		out = append(out, header)
	}
	sort.Strings(out)
	return out
}

func mappingHasHeader(mapping map[string]string, header string) bool {
	for _, mapped := range mapping {
		if mapped == header {
			return true
		}
	}
	return false
}
