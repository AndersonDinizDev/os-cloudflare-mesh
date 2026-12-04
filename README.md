# os-cloudflare-mesh

Plugin nativo do [OPNsense](https://opnsense.org) para conectar o firewall à rede privada **Cloudflare Mesh** como **nó** (participante que anuncia rotas CIDR), usando MASQUE/QUIC (Connect-IP).

> **Status: em uso em produção.** O plugin roda em um OPNsense 26.7 real, com pacotes assinados (`cloudflare-mesh-0.2.3` + `os-cloudflare-mesh-0.2_2`). Segurança, rotas do perfil, ordem de boot, MTU e documentação concluídos; falta o upstream no FreeBSD/OPNsense. Histórico e detalhes em [CHANGELOG.md](CHANGELOG.md).

## O que o plugin faz

- Registra o OPNsense como **nó de Mesh** a partir do token gerado no painel da Cloudflare.
- Abre um túnel MASQUE/QUIC e cria uma interface TUN atribuível (`cfm0`, `cfm1`, …).
- Deixa roteamento, gateway, NAT e firewall para o OPNsense — o mesmo modelo do plugin de WireGuard.
- Torna a LAN atrás do firewall alcançável pelos demais participantes, via rota CIDR.

## Nó

O plugin configura **um nó por firewall**, em um formulário único (Enabled, Name, Description, Token, MTU e reconnect no advanced). Um nó pode anunciar várias rotas CIDR; múltiplos nós no mesmo firewall não são o caso de uso — alta disponibilidade é o **mesmo token em outro OPNsense**, não dois nós na mesma máquina.

Novos registros usam a interface estável `cfm0`. Um nó existente é migrado automaticamente (UUID, nome, MTU e reconnect preservados).

O botão **Stop** do widget de serviço é temporário: boot, mudança de WAN e eventos de VPN reconciliam e reiniciam nós **habilitados**. Para manter o nó parado, desmarque **Enabled** e clique **Apply** (ou use `cfmesh unregister` pela API/CLI para remover a réplica).

A seção **Node actions → Unregister** para o daemon, remove a réplica na Cloudflare e apaga as chaves locais; as configurações do nó (nome, MTU, interface e regras) são mantidas. Para reconectar, cole um token novo e aplique.

## Requisitos

- OPNsense 26.7 (FreeBSD 15.1, amd64)
- Conta Cloudflare com Zero Trust ativo (plano Free atende)
- Perfil de dispositivo em **MASQUE**

## Idioma

A GUI da v1 fica **100% em inglês**, por decisão de escopo. As strings já seguem o padrão do OPNsense (`gettext` no PHP, `lang._` no Volt, labels nos forms XML), então a tradução pt-BR entra depois que o plugin for aceito no tree oficial, sem refatoração.

## Rotas e firewall

- **Painel da Cloudflare:** as rotas CIDR das sub-redes que a Cloudflare deve entregar **ao** nó (ex.: `192.168.1.0/24` → nó). Ficam só no painel; o nó não as armazena.
- **Split Tunnels (perfil do dispositivo):** as sub-redes que o nó deve enviar **para dentro** do túnel. O registro devolve essa lista em `include_routes`, e o daemon a instala como rotas via `cfmN`, removendo ao parar. As faixas internas da Cloudflare (`100.64.0.0/10`, `172.64.128.0/20`, `2606:4700:cf1::/48`, `2606:4700:0cf1::/48`) são ignoradas de propósito. Mudou o Split Tunnels? Reaplique o nó (novo registro) para atualizar a lista.
- **Rota local da Mesh:** o daemon adiciona automaticamente `100.96.0.0/12` via interface `cfmN` ao subir e remove ao parar, como o cliente oficial da Cloudflare. Não é necessário criar gateway ou rota estática na mão.
- **Firewall:** ao atribuir `cfmN` em Interfaces → Assignments, marque **Enable** e **Lock**; sem o Enable a interface não entra no ruleset e a regra não é aplicada. As regras na interface decidem o que pode entrar e sair; o OPNsense bloqueia por padrão uma interface nova.

## MTU e fragmentação

O nó usa **MTU 1300** na interface `cfmN`, o mesmo valor do cliente oficial. O OPNsense informa esse limite aos hosts da LAN por ICMP (PMTUD), então quem respeita PMTUD ajusta sozinho.

Para equipamentos que ignoram PMTUD (câmeras, IoT, servidores antigos), a Cloudflare recomenda MTU **1280** no host de origem ou **MSS 1240** na interface `CLOUDFLARE` (Interfaces → CLOUDFLARE → MSS), porque `1280 − 20 (IP) − 20 (TCP) = 1240`.

A dupla encapsulação (nó → Cloudflare → nó) adiciona overhead: pacotes perto de 1460 bytes podem passar de 1500 no caminho e ser descartados.

Medição de laboratório (04/12/2026): ICMP acima de 1236 bytes não retornou na faixa Mesh, mas transferências TCP de 5 MB passaram com MTU 1300 — o limite apareceu só no ICMP. Se uma conexão abrir e travar em transferência grande, o ajuste é MTU/MSS, não firewall.

## Estrutura

O repositório segue o padrão de [opnsense/plugins](https://github.com/opnsense/plugins):

```
net/cloudflare-mesh/     # plugin (Makefile, pkg-descr, src/)
ports/net/cloudflare-mesh/ # port FreeBSD do daemon
cmd/cfmesh/              # binário
internal/                # daemon MASQUE, TUN, registro, serviço, estado
Mk/plugins.mk            # regras de empacotamento
```

## Pacotes

O projeto gera dois pacotes:

- `cloudflare-mesh-0.2.3.pkg` — daemon, construído pelo port `net/cloudflare-mesh`;
- `os-cloudflare-mesh-0.2_2.pkg` — plugin, dependente do pacote do port.

Os dois ficam no mesmo repositório `pkg`. O plugin não contém o binário; o `pkg`
instala o daemon como dependência.

## Repositório pkg

Os pacotes são publicados em um repositório **assinado** (RSA). O firewall
verifica o catálogo com a chave pública antes de instalar; um catálogo alterado
é recusado com `signature verification failure` e o `pkg` remove o repositório.

```sh
mkdir -p /usr/local/etc/pkg/keys
cp repo.pub /usr/local/etc/pkg/keys/cloudflare-mesh.pub
```

Exemplo de `/usr/local/etc/pkg/repos/cloudflare-mesh.conf`:

```yaml
cloudflare-mesh: {
  url: "file:///root/repo",
  signature_type: "pubkey",
  pubkey: "/usr/local/etc/pkg/keys/cloudflare-mesh.pub",
  enabled: yes
}
```

```sh
pkg update
pkg install os-cloudflare-mesh
```

Para distribuir por rede, sirva a pasta do repositório por HTTPS. A chave
privada de assinatura fica fora do firewall.

## Solução de problemas

- **Status “not running” ou “Stopped”**: confira `configctl cloudflaremesh status`, `pgrep -af cfmesh` e `/var/log/cloudflaremesh/`. Se o nó está habilitado e registrado, `configctl cloudflaremesh configure` reconcilia (boot, mudança de WAN e eventos de VPN também).
- **Regra não entra no `pf`**: em Interfaces → Assignments a interface `cfmN` precisa de **Enable** e **Lock**. Sem Enable o OPNsense não aplica regras nela.
- **LAN remota não responde**: são três peças — (1) o CIDR no **Split Tunnels** do perfil (o nó instala essas rotas ao subir); (2) a rota no painel **Networking → Mesh → nó → Routes**; (3) regra de firewall na interface `CLOUDFLARE`. O host de destino também precisa devolver o tráfego pelo OPNsense (gateway da LAN).
- **Mudou o Split Tunnels e a rota não apareceu**: reaplique o nó (novo registro) — a lista `include_routes` é lida no registro, não em tempo real.
- **Conexão abre e trava em transferência grande**: é MTU/MSS; ver a seção acima.
- **403 na API com usuário só-leitura**: é o comportamento esperado da ACL (leitura no status, bloqueio nas ações administrativas).
- **Atualização de pacote**: `pkg upgrade os-cloudflare-mesh` preserva a configuração do nó; o daemon reinicia e reconecta.

## Licença

BSD 2-Clause. Ver [LICENSE](LICENSE).
