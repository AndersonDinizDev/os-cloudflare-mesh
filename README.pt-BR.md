# os-cloudflare-mesh

Plugin do [OPNsense](https://opnsense.org) que conecta o firewall à rede privada **Cloudflare Mesh** como nó, usando MASQUE/QUIC (Connect-IP). Registra o nó pelo token do painel, cria a interface TUN `cfm0`, mantém o túnel e instala as rotas. Roteamento, NAT e firewall continuam com o OPNsense.

[English](README.md)

> **Status:** em uso em produção no OPNsense 26.7, com pacotes assinados `cloudflare-mesh-0.2.3` e `os-cloudflare-mesh-0.2_2`. Falta o upstream no FreeBSD e no OPNsense. Histórico em [CHANGELOG.md](CHANGELOG.md).

## Requisitos

- OPNsense 26.7 (FreeBSD 15.1, amd64)
- Conta Cloudflare com Zero Trust ativo (o plano Free atende)
- Perfil de dispositivo em MASQUE

## Instalação

Os pacotes ficam em um repositório assinado (RSA). O firewall verifica o catálogo com a chave pública, e um catálogo alterado é recusado com `signature verification failure`.

```sh
mkdir -p /usr/local/etc/pkg/keys
cp repo.pub /usr/local/etc/pkg/keys/cloudflare-mesh.pub
```

```yaml
# /usr/local/etc/pkg/repos/cloudflare-mesh.conf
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

O `pkg` instala o plugin e o daemon como dependência. Para distribuir por rede, sirva a pasta do repositório por HTTPS. A chave privada de assinatura fica fora do firewall.

## Nó

Um nó por firewall, em um formulário único: Enabled, Name, Description, Token, MTU e reconnect. O token é usado no registro e não é gravado no `config.xml`. Alta disponibilidade é o mesmo token em outro OPNsense, não dois nós na mesma máquina.

O botão **Stop** é temporário: boot, mudança de WAN e eventos de VPN reconciliam e reiniciam nós habilitados. Para manter o nó parado, desmarque **Enabled** e clique **Apply**.

**Node actions > Unregister** para o daemon, remove a réplica na Cloudflare e apaga as chaves locais, mantendo nome, MTU, interface e regras. Para reconectar, cole um token novo e aplique.

## Rotas e firewall

- **Painel da Cloudflare:** rotas CIDR que a Cloudflare deve entregar ao nó, por exemplo `192.168.1.0/24`. Ficam só no painel.
- **Split Tunnels:** sub-redes que o nó deve enviar para dentro do túnel. O registro devolve a lista em `include_routes`, e o daemon a instala via `cfmN`, removendo ao parar. As faixas internas da Cloudflare (`100.64.0.0/10`, `172.64.128.0/20`, `2606:4700:cf1::/48`, `2606:4700:0cf1::/48`) são ignoradas de propósito. Depois de mudar o Split Tunnels, reaplique o nó para atualizar a lista.
- **Rota da Mesh:** o daemon instala `100.96.0.0/12` via `cfmN` ao subir e remove ao parar. Não é preciso criar gateway nem rota estática.
- **Firewall:** em Interfaces > Assignments, atribua `cfmN` com **Enable** e **Lock**. Sem Enable a interface não entra no ruleset e a regra não é aplicada. O OPNsense bloqueia por padrão uma interface nova.

## MTU

O nó cria `cfmN` com MTU 1236, então o OPNsense anuncia MSS 1196 (1236 menos 40 dos cabeçalhos IPv4 e TCP) aos participantes da Mesh.

O valor é conservador de propósito. O túnel adiciona encapsulamento, e num caminho de produção medido pacotes acima de ~1236 bytes foram descartados enquanto os menores passavam. Com MTU maior, um segmento TCP cheio nunca sai do túnel e a conexão trava na primeira transferência grande.

Se o nó ainda estiver com o padrão antigo (1300), ou se você aumentar o MTU, coloque **MSS 1236** na interface `CLOUDFLARE` (Interfaces > CLOUDFLARE > MSS). Esse campo recebe o tamanho do pacote, não o MSS: o OPNsense subtrai 40 no IPv4.

Se uma conexão abrir e travar em transferência grande, o ajuste é esse, não o firewall.

## Solução de problemas

- **Status "not running":** veja `configctl cloudflaremesh status`, `pgrep -af cfmesh` e `/var/log/cloudflaremesh/`. `configctl cloudflaremesh configure` reconcilia um nó habilitado.
- **Regra não entra no `pf`:** confira **Enable** e **Lock** na interface em Interfaces > Assignments.
- **LAN remota não responde:** confira o CIDR no Split Tunnels, a rota no painel em Networking > Mesh > Routes e a regra na interface `CLOUDFLARE`. O host de destino precisa devolver o tráfego pelo OPNsense.
- **Split Tunnels mudou e a rota não apareceu:** reaplique o nó, porque a lista é lida no registro.
- **403 na API com usuário só-leitura:** comportamento esperado da ACL.

## Estrutura

```
net/cloudflare-mesh/        plugin (Makefile, pkg-descr, src/)
ports/net/cloudflare-mesh/  port FreeBSD do daemon
cmd/cfmesh/                 binário
internal/                   daemon MASQUE, TUN, registro, serviço, estado
Mk/                         regras de empacotamento
```

## Idioma

A GUI está em inglês, seguindo o padrão do OPNsense (gettext no PHP, lang._ no Volt, labels nos forms XML). A tradução entra depois do plugin ser aceito no tree oficial.

## Licença

BSD 2-Clause. Ver [LICENSE](LICENSE).
