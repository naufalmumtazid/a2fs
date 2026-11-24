package xbrl

import "archive/zip"

type ReportTarget struct {
	URL     string
	Quarter string
	Year    int
}

type ReportResult struct {
	URL     string
	Quarter string
	Year    int
	Status  string
	Data    *zip.Reader
}
