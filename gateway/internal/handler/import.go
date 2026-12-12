package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"example.com/finance/gateway/internal/httperr"
)

// maxImportSize — наибольший размер CSV-файла импорта. Ledger принимает не больше 1000 строк,
// 1 МиБ хватает с запасом, и файл целиком помещается в одно gRPC-сообщение (до 4 МиБ).
const maxImportSize = 1 << 20

// multipartOverhead — запас на границы и заголовки частей multipart поверх самого файла.
const multipartOverhead = 64 << 10

// ImportTransactions принимает CSV в multipart-поле file и сохраняет транзакции через Ledger.
// Ошибки отдельных строк не делают ответ ошибкой: они приходят в отчёте со статусом 200.
func (h *Handler) ImportTransactions(w http.ResponseWriter, r *http.Request) {
	// Лимит памяти не меньше лимита тела: так файл всегда остаётся в памяти и не пишется во временный каталог.
	const maxBody = maxImportSize + multipartOverhead
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseMultipartForm(maxBody); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httperr.Validation(w, fileTooLargeMessage())
			return
		}
		httperr.Validation(w, `request must be multipart/form-data with a "file" field`)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	file, header, err := r.FormFile("file")
	if err != nil {
		httperr.Validation(w, `multipart field "file" is required`)
		return
	}
	defer file.Close()
	if header.Size > maxImportSize {
		httperr.Validation(w, fileTooLargeMessage())
		return
	}

	data, err := io.ReadAll(file)
	if err != nil {
		httperr.Validation(w, "cannot read uploaded file")
		return
	}

	res, err := h.ledger.ImportTransactions(r.Context(), userID(r), data)
	if err != nil {
		httperr.WriteGRPC(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newImportResponse(res))
}

func fileTooLargeMessage() string {
	return fmt.Sprintf("file is too large, at most %d KiB allowed", maxImportSize>>10)
}
