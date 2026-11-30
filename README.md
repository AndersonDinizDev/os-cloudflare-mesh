# os-cloudflare-mesh

Plugin nativo do [OPNsense](https://opnsense.org) para conectar o firewall à rede privada **Cloudflare Mesh** como **nó** (participante que anuncia rotas CIDR), usando MASQUE/QUIC (Connect-IP).

> **Status: Fase 0 concluída.** O esqueleto do plugin, o binário `cfmesh` (version/register/daemon/service) e os testes base estão no repositório. Registro pela API e túnel MASQUE entram nas fases 1 e 2. Escopo, arquitetura e fases em [PLANO.md](PLANO.md).

## O que o plugin fará

- Registra o OPNsense como **nó de Mesh** a partir do token gerado no painel da Cloudflare.
- Abre um túnel MASQUE/QUIC e cria uma interface TUN atribuível (`cfm0`, `cfm1`, …).
- Deixa roteamento, gateway, NAT e firewall para o OPNsense — o mesmo modelo do plugin de WireGuard.
- Torna a LAN atrás do firewall alcançável pelos demais participantes, via rota CIDR.

## Requisitos

- OPNsense 25.x ou superior (FreeBSD 14, amd64)
- Conta Cloudflare com Zero Trust ativo (plano Free atende)
- Perfil de dispositivo em **MASQUE**

## Estrutura

O repositório segue o padrão de [opnsense/plugins](https://github.com/opnsense/plugins):

```
net/cloudflare-mesh/     # plugin (Makefile, pkg-descr, src/)
go/                      # daemon MASQUE (empacotado como port FreeBSD)
Mk/plugins.mk            # regras de empacotamento
```

## Licença

BSD 2-Clause. Ver [LICENSE](LICENSE).
