package reach

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// Чья страница ошибки: стандартная веб-сервера, короткий ответ PHP или своя у сайта.
func TestRefusal(t *testing.T) {
	const nginx = "<html>\r\n<head><title>404 Not Found</title></head>\r\n<body>\r\n<center><h1>404 Not Found</h1></center>\r\n<hr><center>nginx/1.22.1</center>\r\n</body>\r\n</html>\r\n"
	for body, want := range map[string]Refusal{
		nginx: {Stock: "nginx"},
		strings.Replace(nginx, "nginx/1.22.1", "nginx", 1) + "<!-- a padding to disable MSIE and Chrome friendly error page -->":                                                                                                                       {Stock: "nginx"},
		"<!DOCTYPE HTML PUBLIC \"-//IETF//DTD HTML 2.0//EN\">\n<html><head>\n<title>404 Not Found</title>\n</head><body>\n<h1>Not Found</h1>\n<p>The requested URL was not found on this server.</p>\n<hr>\n<address>Apache</address>\n</body></html>": {Stock: "apache"},
		"File not found.\n":        {Said: NoScript},
		"No input file specified.": {Said: NoOpen},
		"":                         {Empty: true},
		"<h1>404 Not Found</h1><p>nginx is great</p>":      {},
		`{"message":"The route nope could not be found."}`: {},
	} {
		got := readRefusal(&http.Response{Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))})
		if *got != want {
			t.Errorf("%+v, жду %+v: %.60s", *got, want, body)
		}
		if own := body != "" && want == (Refusal{}); got.Own() != own {
			t.Errorf("своя страница %v, жду %v: %.60s", got.Own(), own, body)
		}
	}
}
