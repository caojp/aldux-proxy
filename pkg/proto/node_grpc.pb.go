package proto

import (
	context "context"
	grpc "google.golang.org/grpc"
)

const (
	NodeService_ServiceDesc_ServiceName = "aldux.proto.NodeService"
	AuthService_ServiceDesc_ServiceName = "aldux.proto.AuthService"
)

type UnimplementedNodeServiceServer struct{}

func (UnimplementedNodeServiceServer) Register(context.Context, *RegisterRequest) (*RegisterResponse, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedNodeServiceServer) Heartbeat(context.Context, *HeartbeatRequest) (*HeartbeatResponse, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedNodeServiceServer) ReportTraffic(context.Context, *TrafficReport) (*ReportResponse, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedNodeServiceServer) ReportLogs(context.Context, *LogReport) (*ReportResponse, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedNodeServiceServer) GetConfig(context.Context, *ConfigRequest) (*ConfigResponse, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedNodeServiceServer) PushConfig(context.Context, *PushConfigRequest) (*ConfigUpdate, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedNodeServiceServer) KickUser(context.Context, *KickUserRequest) (*KickUserResponse, error) {
	return nil, grpc.ErrServerStopped
}

type UnimplementedAuthServiceServer struct{}

func (UnimplementedAuthServiceServer) VerifyToken(context.Context, *VerifyTokenRequest) (*VerifyTokenResponse, error) {
	return nil, grpc.ErrServerStopped
}
func (UnimplementedAuthServiceServer) CheckUserStatus(context.Context, *CheckUserStatusRequest) (*CheckUserStatusResponse, error) {
	return nil, grpc.ErrServerStopped
}

type NodeService_PushConfigServer interface {
	grpc.ServerStream
}

func RegisterNodeServiceServer(s grpc.ServiceRegistrar, srv NodeServiceServer) {
	s.RegisterService(&grpc.ServiceDesc{
		ServiceName: NodeService_ServiceDesc_ServiceName,
		HandlerType: (*NodeServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "Register",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(RegisterRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).Register(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/Register",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).Register(ctx, req.(*RegisterRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "Heartbeat",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(HeartbeatRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).Heartbeat(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/Heartbeat",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).Heartbeat(ctx, req.(*HeartbeatRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "ReportTraffic",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(TrafficReport)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).ReportTraffic(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/ReportTraffic",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).ReportTraffic(ctx, req.(*TrafficReport))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "ReportLogs",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(LogReport)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).ReportLogs(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/ReportLogs",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).ReportLogs(ctx, req.(*LogReport))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "GetConfig",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(ConfigRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).GetConfig(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/GetConfig",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).GetConfig(ctx, req.(*ConfigRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "PushConfig",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(PushConfigRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).PushConfig(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/PushConfig",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).PushConfig(ctx, req.(*PushConfigRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "KickUser",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(KickUserRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(NodeServiceServer).KickUser(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.NodeService/KickUser",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(NodeServiceServer).KickUser(ctx, req.(*KickUserRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "node.proto",
	}, srv)
}

func RegisterAuthServiceServer(s grpc.ServiceRegistrar, srv AuthServiceServer) {
	s.RegisterService(&grpc.ServiceDesc{
		ServiceName: AuthService_ServiceDesc_ServiceName,
		HandlerType: (*AuthServiceServer)(nil),
		Methods: []grpc.MethodDesc{
			{
				MethodName: "VerifyToken",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(VerifyTokenRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(AuthServiceServer).VerifyToken(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.AuthService/VerifyToken",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(AuthServiceServer).VerifyToken(ctx, req.(*VerifyTokenRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
			{
				MethodName: "CheckUserStatus",
				Handler: func(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
					in := new(CheckUserStatusRequest)
					if err := dec(in); err != nil {
						return nil, err
					}
					if interceptor == nil {
						return srv.(AuthServiceServer).CheckUserStatus(ctx, in)
					}
					info := &grpc.UnaryServerInfo{
						Server:     srv,
						FullMethod: "/aldux.proto.AuthService/CheckUserStatus",
					}
					handler := func(ctx context.Context, req interface{}) (interface{}, error) {
						return srv.(AuthServiceServer).CheckUserStatus(ctx, req.(*CheckUserStatusRequest))
					}
					return interceptor(ctx, in, info, handler)
				},
			},
		},
		Streams:  []grpc.StreamDesc{},
		Metadata: "node.proto",
	}, srv)
}

type nodeServiceClient struct {
	cc grpc.ClientConnInterface
}

func NewNodeServiceClient(cc grpc.ClientConnInterface) NodeServiceClient {
	return &nodeServiceClient{cc}
}

func (c *nodeServiceClient) Register(ctx context.Context, in *RegisterRequest, opts ...grpc.CallOption) (*RegisterResponse, error) {
	out := new(RegisterResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/Register", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *nodeServiceClient) Heartbeat(ctx context.Context, in *HeartbeatRequest, opts ...grpc.CallOption) (*HeartbeatResponse, error) {
	out := new(HeartbeatResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/Heartbeat", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *nodeServiceClient) ReportTraffic(ctx context.Context, in *TrafficReport, opts ...grpc.CallOption) (*ReportResponse, error) {
	out := new(ReportResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/ReportTraffic", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *nodeServiceClient) ReportLogs(ctx context.Context, in *LogReport, opts ...grpc.CallOption) (*ReportResponse, error) {
	out := new(ReportResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/ReportLogs", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *nodeServiceClient) GetConfig(ctx context.Context, in *ConfigRequest, opts ...grpc.CallOption) (*ConfigResponse, error) {
	out := new(ConfigResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/GetConfig", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *nodeServiceClient) PushConfig(ctx context.Context, in *PushConfigRequest, opts ...grpc.CallOption) (*ConfigUpdate, error) {
	out := new(ConfigUpdate)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/PushConfig", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *nodeServiceClient) KickUser(ctx context.Context, in *KickUserRequest, opts ...grpc.CallOption) (*KickUserResponse, error) {
	out := new(KickUserResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.NodeService/KickUser", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type NodeServiceClient interface {
	Register(ctx context.Context, in *RegisterRequest, opts ...grpc.CallOption) (*RegisterResponse, error)
	Heartbeat(ctx context.Context, in *HeartbeatRequest, opts ...grpc.CallOption) (*HeartbeatResponse, error)
	ReportTraffic(ctx context.Context, in *TrafficReport, opts ...grpc.CallOption) (*ReportResponse, error)
	ReportLogs(ctx context.Context, in *LogReport, opts ...grpc.CallOption) (*ReportResponse, error)
	GetConfig(ctx context.Context, in *ConfigRequest, opts ...grpc.CallOption) (*ConfigResponse, error)
	PushConfig(ctx context.Context, in *PushConfigRequest, opts ...grpc.CallOption) (*ConfigUpdate, error)
	KickUser(ctx context.Context, in *KickUserRequest, opts ...grpc.CallOption) (*KickUserResponse, error)
}

type NodeServiceServer interface {
	Register(context.Context, *RegisterRequest) (*RegisterResponse, error)
	Heartbeat(context.Context, *HeartbeatRequest) (*HeartbeatResponse, error)
	ReportTraffic(context.Context, *TrafficReport) (*ReportResponse, error)
	ReportLogs(context.Context, *LogReport) (*ReportResponse, error)
	GetConfig(context.Context, *ConfigRequest) (*ConfigResponse, error)
	PushConfig(context.Context, *PushConfigRequest) (*ConfigUpdate, error)
	KickUser(context.Context, *KickUserRequest) (*KickUserResponse, error)
}

type authServiceClient struct {
	cc grpc.ClientConnInterface
}

func NewAuthServiceClient(cc grpc.ClientConnInterface) AuthServiceClient {
	return &authServiceClient{cc}
}

func (c *authServiceClient) VerifyToken(ctx context.Context, in *VerifyTokenRequest, opts ...grpc.CallOption) (*VerifyTokenResponse, error) {
	out := new(VerifyTokenResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.AuthService/VerifyToken", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *authServiceClient) CheckUserStatus(ctx context.Context, in *CheckUserStatusRequest, opts ...grpc.CallOption) (*CheckUserStatusResponse, error) {
	out := new(CheckUserStatusResponse)
	err := c.cc.Invoke(ctx, "/aldux.proto.AuthService/CheckUserStatus", in, out, opts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

type AuthServiceClient interface {
	VerifyToken(ctx context.Context, in *VerifyTokenRequest, opts ...grpc.CallOption) (*VerifyTokenResponse, error)
	CheckUserStatus(ctx context.Context, in *CheckUserStatusRequest, opts ...grpc.CallOption) (*CheckUserStatusResponse, error)
}

type AuthServiceServer interface {
	VerifyToken(context.Context, *VerifyTokenRequest) (*VerifyTokenResponse, error)
	CheckUserStatus(context.Context, *CheckUserStatusRequest) (*CheckUserStatusResponse, error)
}
