package cmdb

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

const MaxImportRows = 500

var hostCSVHeader = []string{"hostname", "private_ip", "public_ip", "os", "environment", "owner_id"}

type ImportRowError struct {
	Row     int    `json:"row"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ImportResult struct {
	Total   int              `json:"total"`
	Created int              `json:"created"`
	Errors  []ImportRowError `json:"errors"`
}

type importHostRow struct {
	row         int
	hostname    string
	privateIP   string
	publicIP    string
	os          string
	environment string
	ownerID     uint
}

func ParseHostCSV(reader io.Reader) ([]importHostRow, []ImportRowError, error) {
	csvReader := csv.NewReader(reader)
	csvReader.TrimLeadingSpace = true

	header, err := csvReader.Read()
	if errors.Is(err, io.EOF) {
		return nil, nil, apperror.BadRequest("empty csv")
	}
	if err != nil {
		return nil, nil, apperror.BadRequest("read csv header failed")
	}
	if !matchesHostCSVHeader(header) {
		return nil, nil, apperror.BadRequest("csv header must be hostname,private_ip,public_ip,os,environment,owner_id")
	}
	csvReader.FieldsPerRecord = len(hostCSVHeader)

	rows := make([]importHostRow, 0)
	rowErrors := make([]ImportRowError, 0)
	seenHostnames := make(map[string]int)
	for rowNumber := 2; ; rowNumber++ {
		record, readErr := csvReader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			rowErrors = append(rowErrors, ImportRowError{Row: rowNumber, Field: "row", Message: "invalid csv columns"})
			continue
		}
		if rowNumber-1 > MaxImportRows {
			return nil, nil, apperror.BadRequest("csv contains more than 500 rows")
		}

		row, errs := parseHostCSVRecord(rowNumber, record)
		if firstRow, exists := seenHostnames[row.hostname]; row.hostname != "" && exists {
			errs = append(errs, ImportRowError{Row: rowNumber, Field: "hostname", Message: fmt.Sprintf("duplicate hostname; first appeared at row %d", firstRow)})
		} else if row.hostname != "" {
			seenHostnames[row.hostname] = rowNumber
		}
		if len(errs) > 0 {
			rowErrors = append(rowErrors, errs...)
			continue
		}
		rows = append(rows, row)
	}
	return rows, rowErrors, nil
}

func matchesHostCSVHeader(header []string) bool {
	if len(header) != len(hostCSVHeader) {
		return false
	}
	for index, expected := range hostCSVHeader {
		if strings.ToLower(strings.TrimSpace(header[index])) != expected {
			return false
		}
	}
	return true
}

func parseHostCSVRecord(rowNumber int, record []string) (importHostRow, []ImportRowError) {
	row := importHostRow{
		row: rowNumber, hostname: strings.ToLower(strings.TrimSpace(record[0])),
		privateIP: strings.TrimSpace(record[1]), publicIP: strings.TrimSpace(record[2]),
		os: strings.TrimSpace(record[3]), environment: strings.ToLower(strings.TrimSpace(record[4])),
	}
	errs := make([]ImportRowError, 0)
	if row.hostname == "" {
		errs = append(errs, ImportRowError{Row: rowNumber, Field: "hostname", Message: "hostname is required"})
	}
	for field, value := range map[string]string{"private_ip": row.privateIP, "public_ip": row.publicIP} {
		if value != "" {
			address, err := netip.ParseAddr(value)
			if err != nil {
				errs = append(errs, ImportRowError{Row: rowNumber, Field: field, Message: "invalid IP address"})
			} else if field == "private_ip" {
				row.privateIP = address.String()
			} else {
				row.publicIP = address.String()
			}
		}
	}
	if row.environment == "" {
		errs = append(errs, ImportRowError{Row: rowNumber, Field: "environment", Message: "environment is required"})
	}
	if strings.TrimSpace(record[5]) != "" {
		value, err := strconv.ParseUint(strings.TrimSpace(record[5]), 10, 64)
		if err != nil || value == 0 {
			errs = append(errs, ImportRowError{Row: rowNumber, Field: "owner_id", Message: "owner_id must be a positive integer"})
		} else {
			row.ownerID = uint(value)
		}
	}
	return row, errs
}

func (s *Service) ImportHosts(ctx context.Context, reader io.Reader, scope []string) (ImportResult, error) {
	rows, rowErrors, err := ParseHostCSV(io.LimitReader(reader, 5<<20))
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{Total: len(rows) + len(rowErrors), Errors: rowErrors}
	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return ImportResult{}, err
		}
		if !scopeAllows(scope, row.environment) {
			result.Errors = append(result.Errors, ImportRowError{Row: row.row, Field: "environment", Message: "environment is outside data scope"})
		}
	}
	if len(result.Errors) > 0 {
		// 第一版采用 all-or-nothing：只要一行失败，Repository 就不会收到任何写请求。
		return result, nil
	}

	items := make([]Host, 0, len(rows))
	for _, row := range rows {
		items = append(items, Host{
			Provider: "manual", ExternalID: row.hostname, Hostname: row.hostname,
			PrivateIP: row.privateIP, PublicIP: row.publicIP, OS: row.os,
			Environment: row.environment, OwnerID: row.ownerID,
			Status: HostStatusActive, Version: 1,
		})
	}
	if err := s.repo.CreateHosts(ctx, items); err != nil {
		return ImportResult{}, apperror.Internal("import hosts failed")
	}
	result.Created = len(items)
	return result, nil
}
