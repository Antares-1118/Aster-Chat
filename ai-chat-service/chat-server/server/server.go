package server

import (
	chat_context "ai-chat-service/chat-server/chat-context"
	"ai-chat-service/chat-server/data"
	vector_data "ai-chat-service/chat-server/vector-data"
	"ai-chat-service/pkg/config"
	"ai-chat-service/pkg/log"
	"ai-chat-service/proto"
	"ai-chat-service/services/tokenizer"
	"context"
	"encoding/json"
	"fmt"
	"github.com/golang/protobuf/jsonpb"
	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"
	"google.golang.org/grpc/metadata"
	"io"
	"strconv"
	"strings"
	"time"
)

type chatService struct {
	proto.UnimplementedChatServer
	config     *config.Config
	log        log.ILogger
	data       data.IChatRecordsData
	vectorData vector_data.IChatRecordsData
}

func NewChatService(data data.IChatRecordsData, vectorData vector_data.IChatRecordsData, config *config.Config, log log.ILogger) proto.ChatServer {
	return &chatService{
		config:     config,
		log:        log,
		data:       data,
		vectorData: vectorData,
	}
}

func (s *chatService) ChatCompletion(ctx context.Context, in *proto.ChatCompletionRequest) (*proto.ChatCompletionResponse, error) {
	redisContextCache := chat_context.NewKVCache()
	defer redisContextCache.Close()

	app := s.newApp(in, redisContextCache)
	//敏感词过滤
	ok, msg, err := app.sensitive(in)
	if err != nil {
		s.log.Error(err)
		return nil, err
	}
	if !ok {
		res := app.buildChatCompletionResponse(msg)
		return res, nil
	}
	keywords := app.keywords(in)
	if record := s.findRecord(ctx, keywords); record != nil {
		res := app.buildChatCompletionResponse(record.AIMsg)
		go app.saveCachedContext(in.Id, in.Pid, in.Message, res.Id, record.AIMsg)
		return res, nil
	}

	//创建openai client
	client := app.getOpenaiClient()
	//构建会话请求req
	req, tokens, currTokens, currMessage, err := app.buildChatCompletionRequest(in, false)
	if err != nil {
		return nil, err
	}
	//调用CreateChatCompletion格式化并发送会话请求,返回openai响应
	resp, err := client.CreateChatCompletion(ctx, req)
	if err != nil {
		s.log.Error(err)
		return nil, err
	}
	if len(resp.Choices) == 0 {
		return nil, fmt.Errorf("model returned no choices")
	}
	//构建会话响应res
	res := &proto.ChatCompletionResponse{}
	bytes, err := json.Marshal(resp)
	if err != nil {
		s.log.Error(err)
		return nil, err
	}
	err = jsonpb.UnmarshalString(string(bytes), res)
	if err != nil {
		s.log.Error(err)
		return nil, err
	}
	//使用协程保存会话上下文
	go func() {
		reqContext := &chat_context.ChatMessage{
			ID:      in.Id,
			PID:     in.Pid,
			Message: currMessage,
			Tokens:  currTokens,
		}
		err := app.saveContext(reqContext)
		if err != nil {
			s.log.Error(err)
			return
		}
		resContext := &chat_context.ChatMessage{
			ID:      resp.ID,
			PID:     reqContext.ID,
			Message: resp.Choices[0].Message,
			Tokens:  resp.Usage.CompletionTokens,
		}
		err = app.saveContext(resContext)
		if err != nil {
			s.log.Error(err)
			return
		}
	}()
	go s.saveRecord(&data.ChatRecord{
		UserMsg: in.Message, UserMsgTokens: currTokens, UserMsgKeywords: keywords,
		AIMsg: resp.Choices[0].Message.Content, AIMsgTokens: resp.Usage.CompletionTokens,
		ReqTokens: tokens, CreateAt: time.Now().Unix(),
	})

	return res, err
}
func (s *chatService) ChatCompletionStream(in *proto.ChatCompletionRequest, stream proto.Chat_ChatCompletionStreamServer) error {
	redisContextCache := chat_context.NewKVCache()
	defer redisContextCache.Close()

	app := s.newApp(in, redisContextCache)
	//敏感词过滤
	ok, msg, err := app.sensitive(in)
	if err != nil {
		s.log.Error(err)
		return err
	}
	if !ok {
		//构造消息id
		resId := uuid.New().String()
		//定义起始和结束消息
		startRes := app.buildChatCompletionStreamResponse(resId, "", "")
		endRes := app.buildChatCompletionStreamResponse(resId, "", "stop")
		if err := stream.SetHeader(metadata.Pairs("answer-source", "filter")); err != nil {
			return err
		}
		//发送起始消息
		err = stream.Send(startRes)
		if err != nil {
			s.log.Error(err)
			return err
		}
		//发送流式响应(错误提示)
		resList := app.buildChatCompletionStreamResponseList(resId, msg)
		for _, res := range resList {
			err := stream.Send(res)
			if err != nil {
				s.log.Error(err)
				return err
			}
		}
		//发送结束消息
		err = stream.Send(endRes)
		if err != nil {
			s.log.Error(err)
			return err
		}
		return nil
	}

	keywords := app.keywords(in)
	if cached := s.findRecord(stream.Context(), keywords); cached != nil {
		record := cached.AIMsg
		// 根据本次提示词和缓存答案，估算复用答案所节省的模型请求 token 数。
		_, promptTokens, _, _, statsErr := app.buildChatCompletionRequest(in, false)
		if statsErr != nil {
			s.log.Error(statsErr)
		} else {
			cachedMessage := openai.ChatCompletionMessage{Role: openai.ChatMessageRoleAssistant, Content: record}
			completionTokens, tokenErr := tokenizer.GetTokens(&cachedMessage, app.openaiConf.Model)
			if tokenErr != nil {
				s.log.Error(tokenErr)
			} else {
				setTokenStats(stream, 0, promptTokens+completionTokens)
			}
		}
		resId := uuid.New().String()
		startRes := app.buildChatCompletionStreamResponse(resId, "", "")
		endRes := app.buildChatCompletionStreamResponse(resId, "", "stop")
		if err := stream.SetHeader(metadata.Pairs("answer-source", "cache")); err != nil {
			return err
		}
		err = stream.Send(startRes)
		if err != nil {
			s.log.Error(err)
			return err
		}
		resList := app.buildChatCompletionStreamResponseList(resId, record)
		for _, res := range resList {
			err = stream.Send(res)
			if err != nil {
				s.log.Error(err)
				return err
			}
		}
		err = stream.Send(endRes)
		if err != nil {
			s.log.Error(err)
			return err
		}
		go app.saveCachedContext(in.Id, in.Pid, in.Message, resId, record)
		return nil
	}
	client := app.getOpenaiClient()
	req, promptTokens, currTokens, currMessage, err := app.buildChatCompletionRequest(in, false)
	if err != nil {
		return err
	}
	chatStream, err := client.CreateChatCompletionStream(stream.Context(), req)
	if err != nil {
		//s.busMetrics.ErrQuestionsTotalCounter.Inc()
		s.log.Error(err)
		return err
	}

	defer chatStream.Close()
	if err := stream.SetHeader(metadata.Pairs("answer-source", "model")); err != nil {
		return err
	}
	completionContent := ""
	resultID := ""
	for {
		resp, err := chatStream.Recv()
		if err != nil && err != io.EOF {
			s.log.Error(err)
			return err
		}
		if err == io.EOF {
			break
		}
		if resultID == "" {
			resultID = resp.ID
		}
		// 跳过只有用量统计、没有 choices 的数据块，避免发送尾部元数据前发生越界。
		if len(resp.Choices) == 0 {
			continue
		}
		completionContent += resp.Choices[0].Delta.Content
		res := &proto.ChatCompletionStreamResponse{}
		bytes, err := json.Marshal(resp)
		if err != nil {
			s.log.Error(err)
			return err
		}
		err = jsonpb.UnmarshalString(string(bytes), res)
		if err != nil {
			s.log.Error(err)
			return err
		}
		err = stream.Send(res)
		if err != nil {
			s.log.Error(err)
			return err
		}
	}
	resultMessage := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleAssistant,
		Content: completionContent,
	}
	model := s.config.Chat.Model
	if in.ChatParam != nil && in.ChatParam.Model != "" {
		model = in.ChatParam.Model
	}
	resultTokens, err := tokenizer.GetTokens(&resultMessage, model)
	if err != nil {
		//s.busMetrics.ErrQuestionsTotalCounter.Inc()
		s.log.Error(err)
		return err
	}

	setTokenStats(stream, promptTokens+resultTokens, 0)

	go func() {
		reqContext := &chat_context.ChatMessage{
			ID:      in.Id,
			PID:     in.Pid,
			Message: currMessage,
			Tokens:  currTokens,
		}
		err := app.saveContext(reqContext)
		if err != nil {
			s.log.Error(err)
			return
		}
		resContext := &chat_context.ChatMessage{
			ID:      resultID,
			PID:     reqContext.ID,
			Message: resultMessage,
			Tokens:  resultTokens,
		}
		err = app.saveContext(resContext)
		if err != nil {
			s.log.Error(err)
			return
		}
	}()
	go s.saveRecord(&data.ChatRecord{
		UserMsg: in.Message, UserMsgTokens: currTokens, UserMsgKeywords: keywords,
		AIMsg: completionContent, AIMsgTokens: resultTokens,
		ReqTokens: promptTokens, CreateAt: time.Now().Unix(),
	})

	return nil
}

// token 数为本地估算值，不代表模型服务商的计费用量。
func setTokenStats(stream proto.Chat_ChatCompletionStreamServer, consumed, saved int) {
	stream.SetTrailer(metadata.Pairs(
		"consumed-tokens", strconv.Itoa(consumed),
		"saved-tokens", strconv.Itoa(saved),
	))
}

// 检索失败时回退到大模型；向量对应的问答记录不存在时不复用答案。
func (s *chatService) findRecord(ctx context.Context, keywords []string) *data.ChatRecord {
	if len(keywords) == 0 {
		return nil
	}
	idStr, score, err := s.vectorData.QueryData(ctx, map[string][]string{"keywords": {strings.Join(keywords, ",")}})
	if err != nil {
		s.log.Error(err)
		return nil
	}
	fmt.Printf("%f\n", score)
	if !(score > 0.99) {
		return nil
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		s.log.Error(err)
		return nil
	}
	record, err := s.data.GetById(id)
	if err != nil {
		s.log.Error(err)
		return nil
	}
	return record
}

func (s *chatService) saveRecord(record *data.ChatRecord) {
	if err := s.data.Add(record); err != nil {
		s.log.Error(err)
		return
	}
	if len(record.UserMsgKeywords) == 0 {
		return
	}
	err := s.vectorData.UpsertData(context.Background(), []*vector_data.ChatRecord{{
		ID: strconv.FormatInt(record.ID, 10), KVs: map[string]string{"keywords": strings.Join(record.UserMsgKeywords, ",")},
	}})
	if err != nil {
		s.log.Error(fmt.Errorf("record %d saved, vector indexing failed (reindex this ID): %w", record.ID, err))
	}
}
