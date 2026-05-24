package graph

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"m365dev-keepalive-ng/internal/db"
)

func todoCreateDelete(c *Client, app *db.OAuthApp, token string) apiResult {
	userID := url.PathEscape(app.UserID)
	listURL := fmt.Sprintf("%s/users/%s/todo/lists", graphBase, userID)

	listName := "KeepAlive-" + randomHex(4)
	listBody, _ := json.Marshal(map[string]string{"displayName": listName})
	listResult, listResp := doRequestFull(http.MethodPost, listURL, token, bytes.NewReader(listBody), "")
	if listResult.Err != nil {
		return listResult
	}

	var listData struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(listResp, &listData); err != nil {
		return apiResult{URL: listURL, Err: fmt.Errorf("parse list response: %w", err)}
	}

	taskURL := fmt.Sprintf("%s/users/%s/todo/lists/%s/tasks", graphBase, userID, url.PathEscape(listData.ID))
	taskPayload, _ := json.Marshal(map[string]any{
		"title": fmt.Sprintf("Keepalive task %s", time.Now().UTC().Format(time.RFC3339)),
		"body": map[string]string{
			"content":     randomBody(),
			"contentType": "text",
		},
	})
	taskResult, taskResp := doRequestFull(http.MethodPost, taskURL, token, bytes.NewReader(taskPayload), "")
	if taskResult.Err != nil {
		doRequest(http.MethodDelete, listURL+"/"+url.PathEscape(listData.ID), token, nil, "")
		return taskResult
	}

	var taskData struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(taskResp, &taskData); err != nil {
		doRequest(http.MethodDelete, listURL+"/"+url.PathEscape(listData.ID), token, nil, "")
		return apiResult{URL: taskURL, Err: fmt.Errorf("parse task response: %w", err)}
	}

	delTaskURL := fmt.Sprintf("%s/users/%s/todo/lists/%s/tasks/%s", graphBase, userID, url.PathEscape(listData.ID), url.PathEscape(taskData.ID))
	delTaskResult := doRequest(http.MethodDelete, delTaskURL, token, nil, "")
	if delTaskResult.Err != nil {
		doRequest(http.MethodDelete, fmt.Sprintf("%s/users/%s/todo/lists/%s", graphBase, userID, url.PathEscape(listData.ID)), token, nil, "")
		return delTaskResult
	}

	delListURL := fmt.Sprintf("%s/users/%s/todo/lists/%s", graphBase, userID, url.PathEscape(listData.ID))
	delListResult := doRequest(http.MethodDelete, delListURL, token, nil, "")
	delListResult.URL = listURL
	return delListResult
}

func fileUploadDelete(c *Client, app *db.OAuthApp, token string) apiResult {
	userID := url.PathEscape(app.UserID)
	fileName := fmt.Sprintf("keepalive-%d-%s.bin", time.Now().Unix(), randomHex(3))
	uploadURL := fmt.Sprintf("%s/users/%s/drive/root:/%s:/content", graphBase, userID, url.PathEscape(fileName))

	fileSize := randomFileSize()
	fileContent := randomBytes(fileSize)

	uploadResult, uploadResp := doRequestFull(http.MethodPut, uploadURL, token, bytes.NewReader(fileContent), "application/octet-stream")
	if uploadResult.Err != nil {
		return uploadResult
	}

	var itemData struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(uploadResp, &itemData); err != nil {
		return apiResult{URL: uploadURL, Err: fmt.Errorf("parse upload response: %w", err)}
	}

	deleteURL := fmt.Sprintf("%s/users/%s/drive/items/%s", graphBase, userID, url.PathEscape(itemData.ID))
	deleteResult := doRequest(http.MethodDelete, deleteURL, token, nil, "")
	deleteResult.URL = uploadURL
	return deleteResult
}

func mailSendSelf(c *Client, app *db.OAuthApp, token string) apiResult {
	userID := url.PathEscape(app.UserID)
	sendURL := fmt.Sprintf("%s/users/%s/sendMail", graphBase, userID)

	payload, _ := json.Marshal(map[string]any{
		"message": map[string]any{
			"subject": randomSubject(),
			"body": map[string]string{
				"contentType": "Text",
				"content":     randomBody(),
			},
			"toRecipients": []map[string]any{
				{"emailAddress": map[string]string{"address": app.UserID}},
			},
		},
	})

	result := doRequest(http.MethodPost, sendURL, token, bytes.NewReader(payload), "")
	if result.Err == nil && result.StatusCode == http.StatusAccepted {
		result.Snippet = "mail sent successfully"
	}
	return result
}
