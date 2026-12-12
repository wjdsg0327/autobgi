package CDCollectionManagement

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type createCollectionBlacklistItemRequest struct {
	Name    string `json:"name"`
	Item    string `json:"item"`
	Version string `json:"version"`
}

type updateCollectionBlacklistItemRequest struct {
	Name    string `json:"name"`
	OldItem string `json:"oldItem"`
	NewItem string `json:"newItem"`
	Version string `json:"version"`
}

// GetCollectionBlacklists 返回指定账户的采集脚本黑名单。
func GetCollectionBlacklists(context *gin.Context) {
	result, err := ReadCollectionBlacklist(context.Query("name"))
	if err != nil {
		writeCollectionBlacklistError(context, err)
		return
	}
	context.JSON(http.StatusOK, result)
}

// CreateCollectionBlacklistItem 新增指定账户的黑名单条目。
func CreateCollectionBlacklistItem(context *gin.Context) {
	var request createCollectionBlacklistItemRequest
	if !bindCollectionBlacklistJSON(context, &request) {
		return
	}
	result, err := AddCollectionBlacklistItem(request.Name, request.Item, request.Version)
	if err != nil {
		writeCollectionBlacklistError(context, err)
		return
	}
	context.JSON(http.StatusCreated, gin.H{"message": "新增成功", "data": result})
}

// UpdateCollectionBlacklistItemHandler 修改指定账户的黑名单条目。
func UpdateCollectionBlacklistItemHandler(context *gin.Context) {
	var request updateCollectionBlacklistItemRequest
	if !bindCollectionBlacklistJSON(context, &request) {
		return
	}
	result, err := UpdateCollectionBlacklistItem(request.Name, request.OldItem, request.NewItem, request.Version)
	if err != nil {
		writeCollectionBlacklistError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "修改成功", "data": result})
}

// DeleteCollectionBlacklistItemHandler 删除指定账户的黑名单条目。
func DeleteCollectionBlacklistItemHandler(context *gin.Context) {
	var request createCollectionBlacklistItemRequest
	if !bindCollectionBlacklistJSON(context, &request) {
		return
	}
	result, err := DeleteCollectionBlacklistItem(request.Name, request.Item, request.Version)
	if err != nil {
		writeCollectionBlacklistError(context, err)
		return
	}
	context.JSON(http.StatusOK, gin.H{"message": "删除成功", "data": result})
}

func bindCollectionBlacklistJSON(context *gin.Context, request interface{}) bool {
	context.Request.Body = http.MaxBytesReader(context.Writer, context.Request.Body, collectionBlacklistRequestLimit)
	if err := decodeCollectionBlacklistJSON(context, request); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			context.JSON(http.StatusRequestEntityTooLarge, gin.H{"code": "request_too_large", "message": "请求内容超过大小限制"})
			return false
		}
		context.JSON(http.StatusBadRequest, gin.H{"code": "invalid_request", "message": "参数格式错误"})
		return false
	}
	return true
}

func decodeCollectionBlacklistJSON(context *gin.Context, request interface{}) error {
	decoder := json.NewDecoder(context.Request.Body)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return fmt.Errorf("请求体只能包含一个 JSON 对象")
	}
	allowedFields, err := collectionBlacklistJSONFields(request)
	if err != nil || !hasOnlyCollectionBlacklistJSONFields(raw, allowedFields) {
		return fmt.Errorf("请求体包含未知或重复字段")
	}
	strictDecoder := json.NewDecoder(bytes.NewReader(raw))
	strictDecoder.DisallowUnknownFields()
	return strictDecoder.Decode(request)
}

func collectionBlacklistJSONFields(request interface{}) (map[string]struct{}, error) {
	requestType := reflect.TypeOf(request)
	if requestType == nil || requestType.Kind() != reflect.Ptr || requestType.Elem().Kind() != reflect.Struct {
		return nil, fmt.Errorf("请求目标必须是结构体指针")
	}
	fields := make(map[string]struct{}, requestType.Elem().NumField())
	for index := 0; index < requestType.Elem().NumField(); index++ {
		fieldName := strings.Split(requestType.Elem().Field(index).Tag.Get("json"), ",")[0]
		if fieldName == "" || fieldName == "-" {
			continue
		}
		fields[fieldName] = struct{}{}
	}
	return fields, nil
}

func hasOnlyCollectionBlacklistJSONFields(raw []byte, allowedFields map[string]struct{}) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	firstToken, err := decoder.Token()
	if err != nil || firstToken != json.Delim('{') {
		return false
	}
	seenFields := make(map[string]struct{}, len(allowedFields))
	for decoder.More() {
		fieldToken, tokenErr := decoder.Token()
		fieldName, ok := fieldToken.(string)
		if tokenErr != nil || !ok {
			return false
		}
		if _, allowed := allowedFields[fieldName]; !allowed {
			return false
		}
		if _, duplicate := seenFields[fieldName]; duplicate {
			return false
		}
		seenFields[fieldName] = struct{}{}
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return false
		}
	}
	lastToken, err := decoder.Token()
	return err == nil && lastToken == json.Delim('}')
}

func writeCollectionBlacklistError(context *gin.Context, err error) {
	status, code, message := collectionBlacklistHTTPError(err)
	if status >= http.StatusInternalServerError {
		logCDCollectionErrorf("采集黑名单处理失败: %v", err)
	}
	context.JSON(status, gin.H{"code": code, "message": message})
}
