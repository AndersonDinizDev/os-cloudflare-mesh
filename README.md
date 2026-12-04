# os-cloudflare-mesh

Plugin nativo do [OPNsense](https://opnsense.org) para conectar o firewall à rede privada **Cloudflare Mesh** como **nó** (participante que anuncia rotas CIDR), usando MASQUE/QUIC (Connect-IP).

> **Status: fases A–H concluídas.** O plugin está validado em laboratório e instalado em um OPNsense 26.7 de produção. As correções e o hardening pendentes estão na Fase I do plano. Escopo, arquitetura e fases em [PLANO.md](PLANO.md).

## O que o plugin fará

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

- **Painel da Cloudflare:** as rotas CIDR das sub-redes que o nó deve alcançar (ex.: `192.168.1.0/24` → nó). O OPNsense não cria essas rotas.
- **Rota local da Mesh:** o daemon adiciona automaticamente `100.96.0.0/12` via interface `cfmN` ao subir e remove ao parar, como o cliente oficial da Cloudflare. Não é necessário criar gateway ou rota estática na mão.
- **Firewall:** ao atribuir `cfmN` em Interfaces → Assignments, marque **Enable** e **Lock**; sem o Enable a interface não entra no ruleset e a regra não é aplicada. As regras na interface decidem o que pode entrar e sair; o OPNsense bloqueia por padrão uma interface nova.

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

- `cloudflare-mesh-0.2.0.pkg` — daemon, construído pelo port `net/cloudflare-mesh`;
- `os-cloudflare-mesh-0.2_1.pkg` — plugin, dependente do pacote do port.

Os dois ficam no mesmo repositório `pkg`. Num OPNsense com o repositório configurado:

```sh
pkg install os-cloudflare-mesh
```

O plugin não contém o binário; o `pkg` instala o daemon como dependência.

## Repositório pkg

O laboratório usa um repositório `file://` sem assinatura. Em produção, assine
com `pkg-key`, sirva por HTTPS e use `signature_type: fingerprints`.

Exemplo de `/usr/local/etc/pkg/repos/cloudflare-mesh-lab.conf`:

```yaml
cloudflare-mesh-lab: {
  url: "file:///caminho/do/repo",
  signature_type: "none",
  enabled: yes
}
```

```sh
pkg update
pkg install os-cloudflare-mesh
```

## Licença

BSD 2-Clause. Ver [LICENSE](LICENSE).
