PORTNAME=	cloudflare-mesh
DISTVERSIONPREFIX=	v
DISTVERSION=	0.2.0
CATEGORIES=	net

MAINTAINER=	andersondiniz159@gmail.com
COMMENT=	Cloudflare Mesh node daemon
WWW=		https://github.com/AndersonDinizDev/os-cloudflare-mesh

LICENSE=	BSD2CLAUSE
LICENSE_FILE=	${WRKSRC}/LICENSE

USES=		go:modules

CGO_ENABLED=	0

GO_MODULE=	github.com/AndersonDinizDev/os-cloudflare-mesh
GO_TARGET=	./cmd/cfmesh
GO_LDFLAGS=	-X github.com/AndersonDinizDev/os-cloudflare-mesh/internal/version.Version=${DISTVERSION}

PLIST_FILES=	sbin/cfmesh

do-install:
	${INSTALL_PROGRAM} ${GO_WRKDIR_BIN}/cfmesh ${STAGEDIR}${PREFIX}/sbin/cfmesh

.include <bsd.port.mk>
