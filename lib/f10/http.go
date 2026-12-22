// Package f10 通过通达信 TQLEX HTTP 接口查询沪深北股票的历史财务报表和股本结构。
package f10

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/injoyai/tdx/v2/protocol"
)

const endpoint = "http://static.tdx.com.cn:7615/TQLEX?Entry=CWServ.tdxf10_gg_"

var client = &http.Client{Timeout: 30 * time.Second}

type resultSet struct {
	Count   *int
	ColName []string
	Content [][]json.RawMessage
}

func query(code, table string) ([]resultSet, error) {
	i, err := protocol.ParseInstrument(code)
	if err != nil {
		return nil, err
	}
	// HTTP 请求只带裸代码。先校验品类，避免把 sh.000001 查成深市股票。
	if i.Kind() != protocol.SecurityStock ||
		(i.Exchange != protocol.ExchangeSH && i.Exchange != protocol.ExchangeSZ && i.Exchange != protocol.ExchangeBJ) {
		return nil, fmt.Errorf("F10 财报仅支持沪深北 A 股: %s", code)
	}
	entry, params := "cwfx", []string{i.Code, table, ""}
	if table == "gbjg" {
		entry, params = "gbjg", []string{i.Code, table}
	}
	body, err := json.Marshal(struct{ Params []string }{params})
	if err != nil {
		return nil, err
	}
	resp, err := client.Post(endpoint+entry, "application/json; charset=utf-8", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("F10 %s %s HTTP 状态: %d", i, table, resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var reply struct {
		ErrorCode  *int
		ResultSets []resultSet
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, fmt.Errorf("F10 %s %s: %w", i, table, err)
	}
	if reply.ErrorCode == nil {
		return nil, fmt.Errorf("F10 %s %s 缺少 ErrorCode", i, table)
	}
	if *reply.ErrorCode != 0 {
		return nil, fmt.Errorf("F10 %s %s ErrorCode=%d", i, table, *reply.ErrorCode)
	}
	if len(reply.ResultSets) == 0 {
		return nil, fmt.Errorf("F10 %s %s 缺少结果集", i, table)
	}
	for j, set := range reply.ResultSets {
		if set.Count == nil || *set.Count != len(set.Content) || len(set.ColName) == 0 {
			return nil, fmt.Errorf("F10 %s %s 结果集 %d 行数或列名无效", i, table, j)
		}
		for k, row := range set.Content {
			if len(row) != len(set.ColName) {
				return nil, fmt.Errorf("F10 %s %s 结果集 %d 第 %d 行列数不符", i, table, j, k+1)
			}
		}
	}
	return reply.ResultSets, nil
}
