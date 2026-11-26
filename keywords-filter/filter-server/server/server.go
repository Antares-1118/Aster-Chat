package server

import (
	"context"
	"keywords-filter/pkg/filter"
	"keywords-filter/proto"
)

type filterService struct { //定义filterService结构体
	proto.UnimplementedFilterServer
	filter filter.IFilter
}

func NewFilterService(filter filter.IFilter) proto.FilterServer { //初始化
	//先建好IFilter实例, NewFilterService调用时, 新建filterService结构体实例并填充filter
	return &filterService{
		filter: filter,
	}
}

func (s *filterService) Validate(_ context.Context, in *proto.FilterReq) (*proto.ValidateRes, error) {
	ok, word := s.filter.Validate(in.Text)
	return &proto.ValidateRes{
		Ok:      ok,
		Keyword: word,
	}, nil
}
func (s *filterService) FindAll(_ context.Context, in *proto.FilterReq) (*proto.FindAllRes, error) {
	words := s.filter.FindAll(in.Text)
	return &proto.FindAllRes{
		Keywords: words,
	}, nil
}
