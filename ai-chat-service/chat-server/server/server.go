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
	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"
	"io"
	"strconv"

	"github.com/golang/protobuf/jsonpb"
	"github.com/sashabaranov/go-openai"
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
	redisContextCache := chat_context.NewRedisCache()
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
	//近似语义查询
	db_text, score, err := s.vectorData.QueryData(context.Background(), in.Message)
	if err != nil {
		s.log.Error(err)
	}
	if score > 0.99 {
		record, err := redisContextCache.Get_QA(db_text)
		if err != nil {
			s.log.Error(err)
		} else {
			res := app.buildChatCompletionResponse(record)
			return res, nil
		}
	}

	//创建openai client
	client := app.getOpenaiClient()
	//构建会话请求req
	req, _, currTokens, currMessage, err := app.buildChatCompletionRequest(in, false)
	//调用CreateChatCompletion格式化并发送会话请求,返回openai响应
	resp, err := client.CreateChatCompletion(ctx, req)
	if err != nil {
		s.log.Error(err)
		return nil, err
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
	//启用协程保存上下文到缓存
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
		err = app.saveContext_QA(reqContext, resContext)
		if err != nil {
			s.log.Error(err)
			return
		}
	}()
	//启用协程保存上下文到数据库
	go func() {
		//保存到向量数据库
		err = s.vectorData.UpsertData(context.Background(), in.Message)
		if err != nil {
			s.log.Error(err)
			return
		}
	}()
	return res, err
}
func (s *chatService) ChatCompletionStream(in *proto.ChatCompletionRequest, stream proto.Chat_ChatCompletionStreamServer) error {
	redisContextCache := chat_context.NewRedisCache()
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

	//近似语义查询
	db_text, score, err := s.vectorData.QueryData(context.Background(), in.Message)
	if err != nil {
		s.log.Error(err)
	}
	if score > 0.99 {
		//在数据库找记录所对应的id,如果有直接返回流式响应
		record, err := redisContextCache.Get_QA(db_text)
		if err != nil {
			s.log.Error(err)
		} else {
			// Estimate the avoided model request using this prompt and cached answer.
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
			return nil
		}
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
		// Skip usage-only chunks without choices instead of panicking before trailers.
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
		err = app.saveContext_QA(reqContext, resContext)
		if err != nil {
			s.log.Error(err)
			return
		}
	}()
	go func() {
		//保存到向量数据库
		err = s.vectorData.UpsertData(context.Background(), in.Message)
		if err != nil {
			s.log.Error(err)
			return
		}
	}()
	return nil
}

// Token counts are local estimates, not provider billing usage.
func setTokenStats(stream proto.Chat_ChatCompletionStreamServer, consumed, saved int) {
	stream.SetTrailer(metadata.Pairs(
		"consumed-tokens", strconv.Itoa(consumed),
		"saved-tokens", strconv.Itoa(saved),
	))
}
