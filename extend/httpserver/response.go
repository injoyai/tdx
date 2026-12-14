package httpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// Response 统一响应结构
type Response struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data any    `json:"data"`
}

// respondOK 成功响应
func respondOK(w http.ResponseWriter, data any) {
	body, err := json.Marshal(Response{Code: 0, Msg: "ok", Data: data})
	if err != nil {
		respondErr(w, http.StatusInternalServerError, "响应数据无法编码为 JSON")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(append(body, '\n'))
}

// respondErr 错误响应
func respondErr(w http.ResponseWriter, httpCode int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpCode)
	_ = json.NewEncoder(w).Encode(Response{Code: 1, Msg: msg, Data: nil})
}

// ---- 参数解析辅助 ----

func queryStr(r *http.Request, key string) (string, error) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return "", fmt.Errorf("参数 %s 不能为空", key)
	}
	return v, nil
}

func queryUint8(r *http.Request, key string) (uint8, error) {
	s, err := queryStr(r, key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(s, 10, 8)
	if err != nil {
		return 0, fmt.Errorf("参数 %s 格式错误: %s", key, s)
	}
	return uint8(n), nil
}

func queryUint16(r *http.Request, key string) (uint16, error) {
	s, err := queryStr(r, key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(s, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("参数 %s 格式错误: %s", key, s)
	}
	return uint16(n), nil
}

func queryUint32(r *http.Request, key string) (uint32, error) {
	s, err := queryStr(r, key)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("参数 %s 格式错误: %s", key, s)
	}
	return uint32(n), nil
}
