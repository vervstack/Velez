package authtokens

import (
	"slices"
	"strings"
	"sync"

	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	velezPackage = "velez_api"
)

var (
	deletePrefixes   = []string{"Drop", "Delete", "Remove", "Revoke"}
	readOnlyPrefixes = []string{"Get", "List", "Check", "Search", "Preview", "Watch", "Version", "Ping"}

	catalogOnce = sync.OnceValue(buildCatalog)
	methodsOnce = sync.OnceValue(buildMethodSet)
)

func Catalog() []*pb.AuthRpcGroup {
	return catalogOnce()
}

func ValidMethods() map[string]struct{} {
	return methodsOnce()
}

func buildCatalog() []*pb.AuthRpcGroup {
	groups := make([]*pb.AuthRpcGroup, 0)

	protoregistry.GlobalFiles.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if string(fd.Package()) != velezPackage {
			return true
		}

		services := fd.Services()
		for i := range services.Len() {
			svc := services.Get(i)
			methods := make([]*pb.AuthRpcMethod, 0, svc.Methods().Len())

			for j := range svc.Methods().Len() {
				m := svc.Methods().Get(j)
				fullMethod := "/" + string(svc.FullName()) + "/" + string(m.Name())

				methods = append(methods, &pb.AuthRpcMethod{
					Name:       string(m.Name()),
					FullMethod: fullMethod,
					Kind:       classifyMethod(m),
				})
			}

			slices.SortFunc(methods, func(a, b *pb.AuthRpcMethod) int {
				return strings.Compare(a.GetName(), b.GetName())
			})

			groups = append(groups, &pb.AuthRpcGroup{
				Name:     string(svc.Name()),
				FullName: string(svc.FullName()),
				Methods:  methods,
			})
		}

		return true
	})

	slices.SortFunc(groups, func(a, b *pb.AuthRpcGroup) int {
		return strings.Compare(a.GetName(), b.GetName())
	})

	return groups
}

func buildMethodSet() map[string]struct{} {
	set := make(map[string]struct{})

	for _, group := range Catalog() {
		for _, method := range group.GetMethods() {
			set[method.GetFullMethod()] = struct{}{}
		}
	}

	return set
}

func classifyMethod(m protoreflect.MethodDescriptor) pb.AuthRpcKind {
	name := string(m.Name())
	httpMethod := ""

	if opts, ok := m.Options().(*descriptorpb.MethodOptions); ok && opts != nil {
		rule, ruleOk := proto.GetExtension(opts, annotations.E_Http).(*annotations.HttpRule)
		if ruleOk && rule != nil {
			switch {
			case rule.GetGet() != "":
				httpMethod = "GET"
			case rule.GetDelete() != "":
				httpMethod = "DELETE"
			}
		}
	}

	if hasAnyPrefix(name, deletePrefixes) || httpMethod == "DELETE" {
		return pb.AuthRpcKind_AUTH_RPC_KIND_DELETE
	}

	if hasAnyPrefix(name, readOnlyPrefixes) || httpMethod == "GET" {
		return pb.AuthRpcKind_AUTH_RPC_KIND_READ_ONLY
	}

	return pb.AuthRpcKind_AUTH_RPC_KIND_READ_WRITE
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}

	return false
}
