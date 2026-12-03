# os-cloudflare-mesh

Plugin nativo do [OPNsense](https://opnsense.org) para conectar o firewall à rede privada **Cloudflare Mesh** como **nó** (participante que anuncia rotas CIDR), usando MASQUE/QUIC (Connect-IP).

> **Status: Fase F em andamento.** O daemon `cfmesh` está validado em FreeBSD e o plugin já tem modelo, grade, registro pela GUI e página de status. Escopo, arquitetura e fases em [PLANO.md](PLANO.md).

## O que o plugin fará

- Registra o OPNsense como **nó de Mesh** a partir do token gerado no painel da Cloudflare.
- Abre um túnel MASQUE/QUIC e cria uma interface TUN atribuível (`cfm0`, `cfm1`, …).
- Deixa roteamento, gateway, NAT e firewall para o OPNsense — o mesmo modelo do plugin de WireGuard.
- Torna a LAN atrás do firewall alcançável pelos demais participantes, via rota CIDR.

## Requisitos

- OPNsense 25.x ou superior (FreeBSD 14, amd64)
- Conta Cloudflare com Zero Trust ativo (plano Free atende)
- Perfil de dispositivo em **MASQUE**

## Idioma

A GUI da v1 fica **100% em inglês**, por decisão de escopo. As strings já seguem o padrão do OPNsense (`gettext` no PHP, `lang._` no Volt, labels nos forms XML), então a tradução pt-BR entra depois que o plugin for aceito no tree oficial, sem refatoração.

## Estrutura

O repositório segue o padrão de [opnsense/plugins](https://github.com/opnsense/plugins):

```
net/cloudflare-mesh/     # plugin (Makefile, pkg-descr, src/)
cmd/cfmesh/              # binário
internal/                # daemon MASQUE, TUN, registro, serviço, estado
Mk/plugins.mk            # regras de empacotamento
```

## Licença

BSD 2-Clause. Ver [LICENSE](LICENSE).
