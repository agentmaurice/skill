# X1/X4 — connexion et exécution depuis un agent de code

Cette fiche est la référence opératoire du ticket AGENT-2506. Elle sépare la
découverte d’une connexion, l’exécution d’un Workflow publié et la délégation
d’un plan. Une Skill ne donne aucun droit : le serveur revalide l’identité, la
portée, la version publiée et la révocation à chaque effet.

## Choisir le mode

| Mode | Connexion | Catalogue attendu | Usage |
|---|---|---|---|
| MCP personnel | `maurice.search`, `maurice.explain`, `maurice.execute` | trois outils front door | Workflow ou procédure publiée sous mandat explicite |
| External Inception Builder | bootstrap `amb_…` via le client MCP | outils `inception_architecture_*` et `inception_agent_spec_*` | authoring et plan Agent Spec ; aucun droit runtime ajouté |
| Délégation Application | clé `X-API-Key` d’une Application | `inception_tasks_capabilities`, `inception_tasks_submit`, `inception_tasks_get`, `inception_tasks_events`, `inception_tasks_cancel` | Job/graph durable et plan complet autorisé |

Une clé d’Application n’est pas un mandat personnel et le Builder n’est pas un
canal d’exécution. Si le catalogue ne contient pas l’outil requis, rapporter le
mode et le droit manquant ; ne pas essayer une route privée.

## Exemple Codex — Workflow simple

Après connexion explicite du MCP au projet, demander à Codex :

```text
Recherche le Workflow publié de qualification de prospects.
Utilise maurice.search, puis maurice.explain sur la référence exacte.
Si le plan est admissible, exécute-le avec la même référence, l'entrée validée,
expected_plan_hash et idempotency_key=agent-2506-codex-simple-1.
Lis structured_content et donne le résultat métier, son statut et son reçu.
```

Le rejeu utilise exactement la même référence, entrée, hash et clé. Un état
`pending` ou `awaiting_approval` est une attente : présenter le lien humain
retourné par One et reprendre après décision, sans cliquer ni fabriquer une
nouvelle clé. `completed` sur une carte ne prouve pas le résultat métier.

## Exemple Claude Code — plan complet

Dans une session Claude Code chargée avec `/maurice:maurice` :

```text
Utilise swarm avec la cible déjà sélectionnée. Vérifie d'abord le catalogue
et les capacités, puis soumets le plan ci-dessous par la délégation
d'Application. Reprends le suivi avec le curseur retourné et lis le résultat.
Ne relance pas si l'état est pending, blocked, failed ou si la révision diverge.
```

Commande réelle, avec des chemins locaux explicitement choisis et sans secret
dans le plan :

```bash
maurice job --as-application <application-key-name> graph submit \
  --agent <agent-id> --plan <plan.json> \
  --idempotency-key agent-2506-claude-plan-1 --json
maurice job --as-application <application-key-name> graph get <graph-id> --json
maurice job --as-application <application-key-name> graph events <graph-id> \
  --after <sequence> --json
```

Le nom de clé est une sélection de configuration ; sa valeur ne doit jamais
être imprimée ou copiée dans un fichier partagé. Le plan reste borné par ses
Workflows publiés, le budget, le délai, les nœuds et les approbations.

## Reprise et limites

- Reprendre conserve la cible, la référence, l’entrée, la clé d’idempotence et
  le `plan_hash`; le curseur d’événements reprend au dernier `sequence`.
- `completed`, `failed`, `cancelled` et `blocked` sont des états distincts.
  Une exécution acceptée ou un Job créé n’est pas une preuve de résultat.
- Une clé expirée/révoquée, une portée insuffisante ou un conflit de révision
  bloque le parcours. Ne pas contourner avec une nouvelle cible ou une nouvelle
  clé.
- Les limites de sortie, de délai, de budget, de pagination et de qualification
  dépendent de la version réellement livrée ; Doctor prouve au mieux handshake
  et catalogue, jamais la qualification métier.

## Rejeu sans secret

Depuis la racine du dépôt chatserver, préparer le One jetable décrit dans
`scripts/agentjob-qualification/AGENT-2506.md`. Le parcours de délégation
exerce la CLI et MCP dans une même session de test.

```bash
python3 -B scripts/agentjob-qualification/delegation.py --sandbox "$sandbox" --port "$PORT" --application admission-app
python3 -B scripts/agentjob-qualification/campaign.py --sandbox "$sandbox" --port "$PORT"
```

Conserver les clés dans le répertoire privé du banc. Vérifier le même
identifiant après rejeu et la conformité du rapport aux données de test.

## Demander une procédure à Codex ou à Claude Code

```text
Recherche les procédures de campagne visibles dans mon Application.
Fais expliquer la procédure installée avec la région Finistère.
Résume le résultat attendu, les limites et la décision demandée.
Si le mandat le permet, utilise la référence, les paramètres et le hash
inchangés, avec la clé campagne-exemple-1. Retrouve le graphe en répétant
la même opération. Donne-moi les deux brouillons sans les envoyer.
```

Pour le MCP personnel, employer `kind: ["procedure"]` puis la référence opaque
de la découverte. Respecter `execution_supported` et `gesture_policy`. Un accord
requis doit être donné par la personne. Une unité par Workflow est réservée
sur chaque quota borné à l’admission, sans nouveau débit au rejeu. Contrôler
`graph_id`, le reçu et `result.validated` avant de présenter `result.business`.
Un plan libre exige la délégation d’Application.

La qualification locale de la délégation utilise les exécutables Codex et Claude
Code et un modèle de test en boucle locale. Depuis le banc de test du pilote,
lancer `scripts/agentjob-qualification/external_clients.py` avec les mêmes options
`--sandbox` et `--port` puis `--client codex` ou `--client claude`. Le test exige
les cinq appels réussis sur One et reprend une session MCP avant la lecture des
événements. Il vérifie le protocole et les droits de l’Application. Il ne mesure
pas la qualité de sélection d’un modèle génératif.
