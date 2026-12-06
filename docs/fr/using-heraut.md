# Utiliser Héraut

*[English](../en/using-heraut.md) · Français*

Héraut se lit dans un navigateur, en application installée (PWA) ou dans
l'app Android. Les trois montrent la même interface.

## Se connecter

Dans un navigateur, on se connecte avec le mot de passe, ou avec ton
fournisseur d'identité (OIDC : Authelia, Authentik, Keycloak, Pocket
ID…), selon ce que le serveur propose. Avec les deux, le mot de passe
vient d'abord, puis **Se connecter avec OIDC** sous « ou » ; le bouton
nomme le fournisseur (« Se connecter avec Authelia ») si
l'administrateur a réglé `HERAUT_OIDC_NAME`. La session dure 90 jours,
prolongés à chaque utilisation.

Le mot de passe se définit, ou se réinitialise en cas d'oubli, sur le
serveur ; il se saisit dans le terminal, jamais sur la ligne de commande.
Le remplacer déconnecte tous les navigateurs :

```sh
heraut admin password           # --clear le retire
```

Il se change aussi dans **Réglages → Appareils** (voir
[Appareils](#appareils)).

Choisis une phrase de passe longue : le mot de passe ouvre à lui seul une
session, sans le second facteur du fournisseur. Les essais ratés sont
limités : 5 par minute depuis une adresse (depuis un bloc IPv6 /64), et
après 20 échecs en 10 minutes, quelles que soient les adresses, la
connexion par mot de passe est suspendue 15 minutes. Le fournisseur et
les liens de secours fonctionnent toujours pendant ce temps.

Si le fournisseur est indisponible et qu'aucun mot de passe n'est défini, l'administrateur peut générer un lien de
connexion de secours, valable 5 minutes et une seule fois :

```sh
heraut admin login-link
```

L'app Android, elle, n'a pas besoin du fournisseur : l'appairage suffit (voir
[App Android](#app-android)).

## L'accueil

L'accueil résume ce qui demande de l'attention. C'est ce qui s'affiche à
l'ouverture (sauf si un lien ou une notification ouvre un salon) ; sur
téléphone, la liste des salons est juste derrière, un cran en arrière.
Sur ordinateur, le logo **Héraut** y ramène ; partout,
la ligne **Accueil**, en tête de la liste des salons, y mène (adresse
`/accueil`) : ses badges comptent les erreurs (urgents compris) en rouge,
les avertissements en jaune et les salons silencieux en bleu. Il se met à
jour en direct. Son en-tête répète ce résumé : erreurs, avertissements
et messages non lus. Cinq parties :

- **À traiter** : les messages que tu as mis de côté pour plus tard (voir
  les actions sur un message, dans [Lire les messages](#lire-les-messages)),
  le dernier mis en premier. Elle n'apparaît que si elle n'est pas vide.
  **Traité** retire un message de la liste.
- **Problèmes récents** : les messages urgents, d'erreur ou
  d'avertissement des dernières 24 heures, un par fil, les cinq derniers
  d'abord (**Voir les N autres** affiche le reste). Ceux dont le fil
  s'est rétabli depuis, ou marqués comme résolus, se replient en une
  ligne, « 2 incidents résolus », qui se déplie (avec la durée de la
  panne). **Marquer résolu**, sur un problème en cours, le marque comme
  résolu à la main : pour une alerte qui n'envoie jamais de retour à la
  normale.
  **Rouvrir** l'annule.
- **Salons silencieux** : les salons, ou les [fils](#lire-les-messages)
  d'un salon, qui n'ont rien envoyé depuis plus longtemps que d'habitude
  (« rien depuis 3 j · d'habitude chaque jour »). Un rapport de sauvegarde
  qui s'arrête de venir se voit ici. **Ignorer** ne surveille plus ce salon
  ou ce fil (voir [Le rythme d'un salon](#le-rythme-dun-salon)).
- **À lire** : les salons qui ont des non-lus (hors salons muets), avec
  leurs trois derniers messages, le plus récent de chaque fil. Un clic
  ouvre le message ; **Marquer comme lu** vide le salon sans l'ouvrir.
- **Derniers messages** : les dix derniers messages reçus, lus ou non
  (hors salons muets), avec leur salon : la page montre quelque chose
  même quand tout va bien. Un clic ouvre le message.

### Le rythme d'un salon

Héraut apprend le rythme d'un salon et de chacun de ses fils à partir de
leur historique, une fois qu'ils ont envoyé au moins six fois. Seules les
séries régulières sont surveillées : un salon d'alertes, qui envoie au
hasard, n'est jamais signalé, pas plus qu'une série faite surtout de
problèmes (plus de la moitié de ses derniers messages `urgent`, `error` ou
`warning`) : une erreur qui revenait toutes les heures et cesse une fois
corrigée n'est pas un silence. Un rythme déclaré reste surveillé.
Plusieurs messages à quelques minutes
d'écart comptent pour un seul passage. Un intervalle appris entre 27 et
32 jours compte pour un mois du calendrier.

Un salon devient silencieux après l'intervalle habituel plus une marge :
la moitié de l'intervalle, un jour au plus (1 h 30 pour un rythme horaire,
36 h pour un quotidien, 8 jours pour un hebdomadaire, un mois et un jour
pour un mensuel). Un passage manqué se voit donc dans la journée.

Dans le formulaire d'un salon, le réglage **Silence** le change :

- **Rythme appris** : le comportement par défaut ; la **marge** peut y être
  fixée, pour une tâche qui varie (`6h`, `2d`) ;
- **Attendu tous les…** : un rythme déclaré, en minutes, heures, jours,
  semaines ou mois (`90m`, `12h`, `1d`, `1w`, `1mo`, un mois du calendrier),
  utile pour une tâche mensuelle, qui mettrait des mois à être apprise.
  Tant que rien n'est arrivé, le délai compte depuis la déclaration (dans
  l'application ou au premier `apply` qui la donne) : passé l'intervalle
  plus la marge, l'accueil affiche « jamais reçu · attendu chaque mois ».
  Changer l'intervalle repart de ce moment ; changer la marge, non ;
- **Jamais signalé** : ce que fait **Ignorer** sur l'accueil. Les fils du
  salon ne sont plus surveillés non plus, sauf ceux qui ont leur propre
  rythme.

Sous le formulaire, **Rythme des fils** liste les fils ignorés ou réglés
(par l'accueil ou par le fichier), avec « aucun message » pour un fil
déclaré que rien n'a encore alimenté ; **Rythme appris** les remet par
défaut. Le rythme se déclare aussi dans le fichier appliqué par
l'administrateur (`expect_every`, `grace` et `threads`, voir le
[guide d'installation](installing.md#déclarer-salons-et-tokens-dans-un-fichier)).

## Lire les messages

À gauche, la barre latérale liste les salons, rangés par catégorie :

- le **badge** donne le nombre de messages non lus. Il est gris, orange
  si un avertissement est parmi eux, rouge si c'est une erreur ou un
  message urgent. Seuls comptent les problèmes encore en cours, comme sur
  l'accueil : un fil rétabli depuis ou un problème marqué résolu laisse le
  badge gris. Les cartes « À lire » de l'accueil suivent la même règle ;
- une cloche avec un « − » signale un salon en notifications silencieuses
  sur cet appareil, une cloche barrée un salon muet (les mêmes icônes que
  pour les fils) ;
- en haut, la version du serveur à côté de **Héraut**. Un clic dessus
  ouvre la documentation, les notes de cette version et le code source.
  Quand une version plus récente est sortie, un point marque la version
  jusqu'à l'ouverture de ce menu, qui la nomme alors en premier (voir
  `HERAUT_UPDATE_CHECK` dans [Installer](installing.md#configuration)) ;
- **Rechercher** ouvre la [recherche](#rechercher) (aussi Ctrl+K) ;
- **Tout marquer comme lu**, dans le menu de la ligne **Accueil** (clic
  droit, ou appui long sur téléphone), remet tous les compteurs à zéro ;
- en bas, l'état de la connexion (un point vert en temps réel ; l'état à
  la place de l'adresse du serveur hors connexion), et l'accès aux
  **Réglages**, qui affichent aussi la version du serveur, et dans l'app
  Android celle de l'app.

L'en-tête d'un salon montre sa catégorie et, en rouge, le nombre de ses
problèmes encore en cours (comptés comme sur l'accueil).

Un salon ouvert affiche ses messages, du plus ancien au plus récent ; les
nouveaux arrivent en direct. Ils sont marqués comme lus quand tu arrives en
bas de la liste, la page étant visible. Lire un salon sur un appareil
retire aussi ses notifications de l'app Android.

Un salon qui couvre plusieurs jours a un **ascenseur des dates**, qui
représente tout son historique, même ce qui n'est pas encore chargé :
chaque jour y occupe une hauteur à la mesure de son nombre de messages,
avec les mois (ou les jours, sur moins de trois mois) et un point par jour.

- Sur ordinateur, il remplace la barre de défilement, à droite du salon ;
  un curseur indique où tu en es. Au survol, une bulle donne la date et le
  nombre de messages ; un clic mène à ce moment de l'historique, et bouton
  maintenu, le salon suit la souris, comme avec une barre de défilement.
  Tout en bas, il ramène aux derniers messages.
- Sur téléphone, une poignée apparaît pendant le défilement, sur le bord
  droit : fais-la glisser, le salon suit le doigt et les dates
  s'affichent.

Un message peut porter jusqu'à trois [boutons](sending-messages.md#boutons),
sous son contenu : fermer le portail, relancer un service… Le survol
d'un bouton montre ce qu'il appelle (méthode et hôte : « POST
ha.lan:8123 »). Un bouton à confirmer demande un second clic (« Fermer
le portail ? »). Pendant
l'appel, il tourne ; réussi, il se grise avec l'heure (« Fait à 10:32 »)
et un message de Héraut, « Fait : Fermer le portail » (dans la langue
du serveur, `HERAUT_LANGUAGE`), résout le message
dans son fil ; échoué, il donne la raison (« Échec : HTTP 500 ») et reste
disponible pour réessayer. Tous
les appareils voient le résultat en direct. Un bouton avec ↗ ouvre
simplement un lien.

Actions sur un message, au survol sur ordinateur ou par un appui long sur
téléphone :

- **ouvrir le lien** du message, s'il en a un (`click_url`) ;
- **copier le texte**, ou **copier le JSON** : le message au format
  d'envoi de l'API, à renvoyer tel quel pour tester ou rejouer une
  alerte (voir [Envoyer des messages](sending-messages.md)). D'un bouton
  `http`, le serveur ne donne que l'hôte : son adresse est à compléter
  (`https://ha.lan/…`). Sur ordinateur, ces deux copies sont sous **⋯** ;
- **notifications du fil**, sur un message qui appartient à un fil :
  Défaut, Silencieux ou Muet, pour tous les appareils (voir
  [Le mode d'un fil](#le-mode-dun-fil)) ;
- **marquer comme résolu**, sur un message urgent, d'erreur ou
  d'avertissement : il garde sa place et sa couleur, avec la mention
  « Résolu », et l'accueil le range parmi les incidents résolus. Un
  nouveau message d'alerte du même fil reste un problème en cours.
  **Rouvrir** retire la mention ;
- **mettre à traiter** : le message prend l'étiquette « À traiter » et
  rejoint la liste du même nom, en tête de l'accueil, pour s'en occuper
  plus tard (une alerte reçue loin de chez soi). Il en sort par
  **Retirer de À traiter**, un clic sur l'étiquette, **Traité** sur
  l'accueil, ou tout seul quand son problème est réglé : son fil se
  rétablit, il est marqué résolu, ou son action est faite ;
- **marquer comme non lu** : ce message et les suivants redeviennent non
  lus, et la ligne « Nouveaux » se place au-dessus. Le salon ne se remet en
  lu qu'une fois quitté puis rouvert (ou s'il est affiché sur un autre
  appareil). Les notifications déjà vues ne reviennent pas ;
- **supprimer** le message, après confirmation.

Chaque message a une adresse propre, `/c/<salon>/m/<id>` : c'est elle
qu'ouvre une notification. Le message visé (notification, accueil,
recherche) clignote quelques instants, en gardant sa couleur.

Les [messages liés](sending-messages.md#messages-liés), une alerte
puis son retour à la normale, forment un **fil** : le salon n'en montre
que le plus récent, avec en bas de sa carte (ou dessous) le bandeau du
fil, dans sa couleur. Quand le dernier message annonce la résolution, ce
bandeau donne la durée de la panne (« 2 messages précédents · rétabli après 12 min »).
Un succès qui ne suit aucune alerte (une sauvegarde de nouveau réussie)
n'affiche pas d'état : il n'y a rien à résoudre.

**Voir le fil** l'ouvre à côté du salon, ou en plein écran sur
téléphone : tous ses messages, du plus ancien au plus récent, y compris
ceux qui ne sont plus chargés dans le salon. Il se met à jour en direct,
suppressions comprises. La croix, Échap, **Fermer** sur le même bouton, ou sur
ordinateur un clic dans le salon (ailleurs que sur un lien ou un bouton) le
ferment : il repart vers la droite, comme il est venu. Le fil a sa propre
adresse, `/c/<salon>/t/<id>`, et un lien vers un ancien message du fil
(notification, recherche) ouvre le fil sur ce message.

Sur téléphone, un glissement du doigt vers la droite, n'importe où sur
l'écran, remonte d'un niveau : du fil au salon, du salon (ou des réglages)
à la liste des salons. Vers la gauche depuis la liste, il rouvre le
dernier salon, ou son fil s'il était ouvert, ou l'accueil si c'était la
dernière page affichée (ou si rien n'était encore ouvert) : il revient
par la droite, par-dessus la liste. L'écran suit le doigt :
relâché avant le tiers de la largeur, sans élan, il revient en place. Les
blocs de code et tableaux qui défilent de côté gardent leur geste.

Sans réseau, Héraut affiche la dernière copie connue des messages et se
remet à jour dès que le serveur répond. Tant que le serveur ne répond
pas, un bandeau ambre en haut du contenu le signale ; **Réessayer** tente
de se reconnecter sans attendre le prochain essai. Un salon, un fil ou
l'accueil qui n'avait pas été chargé avant la coupure affiche « Pas encore
chargé », et se remplit au retour du réseau.
La copie est gardée 7 jours après le dernier contact avec le serveur,
puis effacée : un appareil perdu ou révoqué ne continue pas d'afficher
les messages.

Après une mise à jour du serveur, une page déjà ouverte (onglet, app)
garde l'ancienne interface : un bandeau « Héraut vX.Y.Z est disponible »
propose alors de **Recharger**. La croix le masque jusqu'à la version suivante.

## Rechercher

**Rechercher**, en haut de la barre latérale, ouvre la recherche ; au
clavier, **Ctrl+K** (⌘K sur Mac) ou **/**. Le champ **Rechercher dans le
salon**, dans l'en-tête d'un salon (une loupe sur écran étroit), l'ouvre
restreinte à ce salon.

- Tape des mots : chaque mot doit se trouver dans le message, et compte
  comme un début de mot (« sauv » trouve « sauvegarde »). Les accents et
  les majuscules ne comptent pas.
- La recherche porte sur le titre, le texte, l'expéditeur et le texte des
  embeds (titres, descriptions, champs, pied).
- Les **filtres**, sous le champ, affinent ou cherchent sans mots :
  **Salon** (tous les salons ou un seul, le salon ouvert en tête de
  liste), **Tonalité** (erreur, avertissement, succès, info, sans tonalité) et
  **Priorité**, plusieurs choix possibles, **Expéditeur** (avec une
  recherche dans la liste) et **Période** (24 heures, 7 ou 30 jours, ou
  entre deux dates). Chaque bouton affiche sa valeur ; **Effacer les
  filtres** les remet tous à zéro.

Les résultats vont du plus récent au plus ancien, les mots trouvés en
surbrillance. Sur ordinateur, les messages trouvés s'affichent aussi en
entier à droite, comme dans leur salon : faire défiler ce côté choisit
le résultat correspondant à gauche, et un clic à gauche (ou les flèches
↑ ↓) fait défiler la droite jusqu'au message. **Entrée** ou un double clic
ouvre le message choisi, et la flèche **›** à droite de chaque message
l'ouvre dans son salon. Sur téléphone,
un toucher ouvre le résultat. Le message s'ouvre dans son salon, même ancien : il
s'affiche avec ses voisins, et **Derniers messages ↓** ramène aux plus
récents. Ouvrir un vieux message ne marque pas le salon comme lu. Un
message remplacé par un plus récent du même fil s'ouvre dans ce fil.

Échap ferme la recherche.

## Salons et catégories

Dans les réglages, ce qui supprime ou coupe quelque chose (**Supprimer**,
**Révoquer**, en rouge) ou le remplace (**Régénérer**, en orange) demande
un second clic : le bouton
devient **Confirmer**, à la même place, et ce qu'il va faire s'affiche
dessous. Un clic ailleurs, ou Échap, annule.

**Réglages → Salons**, ou directement dans la barre latérale :

- le **+** d'une catégorie (au survol sur ordinateur) crée un salon dans
  celle-ci ;
- un **clic droit** sur ordinateur, ou sur téléphone un **appui long**
  relâché sans bouger, ouvre le menu d'un salon (le marquer comme lu,
  choisir ses **notifications sur cet appareil**, le modifier, le
  supprimer) ou d'une catégorie (la modifier, y créer un salon, la
  supprimer) ; dans le vide, il propose de créer un salon ou une
  catégorie.

Créer ou modifier un salon ouvre son formulaire dans les Réglages (créé
depuis une catégorie, il y est déjà rangé) ; une catégorie se modifie
dans une fenêtre par-dessus le salon ouvert, et une suppression s'y
confirme. Ce qui est déclaré dans un fichier ne s'y supprime pas : il
faut le retirer du fichier.

Dans les Réglages, **Nouveau salon** et chaque salon de la liste ouvrent
son formulaire sur un écran à part ; sur téléphone, **Supprimer** est en
bas de ce formulaire.

Un salon reçoit les messages d'un ou plusieurs tokens. Ses réglages :

| Réglage | Rôle |
|---|---|
| Nom | Affiché dans la barre latérale |
| Slug | Identifiant dans les adresses et le champ `channel` des messages : minuscules, chiffres et tirets |
| Icône | Une icône au trait, un logo ou un emoji (voir plus bas), `#` par défaut |
| Couleur | Couleur de l'icône au trait ou de `#`, facultative : une des 14 de la palette, qui a sa version pour le thème clair, ou une couleur à soi (la pipette), la même dans les deux thèmes, avec un avertissement si elle se lit mal sur l'un d'eux |
| Catégorie | Groupe de la barre latérale |
| Notifications par défaut | Mode du salon sur les appareils qui ne l'ont pas changé (voir [Notifications](#notifications)) |
| Rétention | Supprime les messages plus vieux que N jours, ou au-delà des N plus récents. Vide : tout est gardé |
| Silence | Quand l'[accueil](#laccueil) signale le salon comme silencieux, voir [Le rythme d'un salon](#le-rythme-dun-salon) |

La rétention s'applique toutes les heures. Les catégories se créent, se
modifient (nom et icône facultative) et se suppriment (après
confirmation ; leurs salons restent, sans catégorie) sous la liste des
salons. Un salon sans catégorie se range librement parmi les catégories :
en tête, entre deux, ou en bas. L'ordre des salons et des catégories se
règle dans la barre latérale, en les faisant glisser.

Le champ **Icône** (**Choisir une icône** dans le formulaire d'un salon)
ouvre une grille d'icônes courantes, avec un champ au-dessus. Ce qu'on y
tape filtre la grille ; il accepte aussi n'importe quel nom de ces
familles, écrit comme dans Homepage, avec un aperçu avant de choisir :

| Famille | Exemple | Rendu |
|---|---|---|
| [Material Design Icons](https://pictogrammers.com/library/mdi/) | `mdi-server` | Icône au trait, dans la couleur du salon |
| [Simple Icons](https://simpleicons.org/) | `si-proxmox` | Logo d'une marque, dans la couleur du salon |
| [selfh.st icons](https://selfh.st/icons/) | `sh-sonarr` | Logo en couleur |
| [dashboard-icons](https://dashboardicons.com/) | `sonarr` | Logo en couleur |

Le serveur télécharge chaque icône une fois, depuis jsDelivr, et la
garde : tes appareils ne contactent jamais le CDN. Un nom inconnu est
refusé à l'enregistrement. Un emoji reste possible, tapé dans le même
champ ; **Aucune** remet `#` pour un salon, rien pour une catégorie.

Pour **ranger un salon**, glisse-le dans la barre latérale : sur la
moitié basse du titre d'une catégorie, il va à la fin de celle-ci ; entre
deux salons, il s'y place. À la souris, il suffit de le faire glisser ;
sur téléphone, garde le doigt appuyé dessus un instant, puis glisse
(relâché sans bouger, il ouvre son menu). Pour le sortir de toute
catégorie, dépose-le sur la moitié haute du titre d'une catégorie (un
trait au-dessus du titre : il se place juste avant elle), parmi d'autres
salons sans catégorie, ou sur **Hors catégorie**, qui apparaît en bas de
la liste pendant le déplacement.

Une **catégorie** se range de la même façon : glisse son titre, et elle
se place, avec ses salons, avant la catégorie ou le salon sans catégorie
au-dessus duquel tu la lâches (ou en dernier, sous le dernier). Un clic sur le titre, sans
glisser, replie la catégorie : le chevron, juste après son nom, pointe
alors vers la droite, et seuls restent visibles le salon ouvert et ceux qui ont des
non-lus (hors salons muets). Le repli est retenu sur l'appareil.

Deux salons se **fusionnent** en ligne de commande, par l'administrateur
(`heraut admin channel merge`, voir le [guide d'installation](installing.md#administration)) :
les messages de l'un passent dans l'autre, avec leur date, et ses non-lus
le restent. Un salon ouvert à l'écran pendant la fusion laisse place au
salon qui l'a reçu.

## Tokens d'envoi

**Réglages → Tokens**. Un token permet à un script d'envoyer des messages
(voir [Envoyer des messages](sending-messages.md#le-token-denvoi)).

- **Type** : Héraut pour l'API et `heraut-notify` ; **webhook Discord** pour
  les outils tiers qui savent écrire à un webhook Discord (voir
  [Outils tiers](sending-messages.md#outils-tiers--le-webhook-discord)).
- **Salon par défaut** et **salons autorisés** : où le token peut écrire.
- **Débit maximal** : messages par minute.
- **Valeurs par défaut des messages** : expéditeur, avatar, priorité et
  tonalité des messages qui n'en donnent pas. L'avatar se choisit comme
  l'icône d'un salon (grille, nom d'icône, emoji, 1 ou 2 lettres) ou par
  l'URL d'une image : le serveur la télécharge aussitôt pour l'afficher,
  et la refuse avec la raison si elle ne passerait pas (adresse privée,
  SVG, plus de 5 Mo…).

**Nouveau token** et chaque token de la liste ouvrent son formulaire sur
un écran à part ; sur téléphone, **Régénérer** et **Révoquer** sont en bas
de ce formulaire. Un token déclaré dans un fichier y montre ses réglages
sans pouvoir les changer.

Le secret n'est montré qu'une fois, à la création : copie-le tout de suite.

- **Régénérer** donne un nouveau secret au token, en cas de perte ou de
  fuite. L'ancien est refusé dès la requête suivante ; le nom, les salons,
  le débit et les messages ne changent pas. Pour un token webhook Discord,
  la case **En faire un token Héraut** le convertit au passage : il accède
  alors à toute l'API native, mais l'URL du webhook ne marche plus.
- **Révoquer** coupe le token immédiatement. Un token révoqué peut ensuite
  être supprimé de la liste.

## Éléments gérés par fichier

Un salon, une catégorie ou un token marqué **fichier** est déclaré dans un
fichier appliqué par l'administrateur (`heraut admin apply`, voir le
[guide d'installation](installing.md#déclarer-salons-et-tokens-dans-un-fichier)).

- Un **salon** se modifie dans les réglages et se range dans la barre
  latérale comme les autres, sauf son slug, qui le relie au fichier. Ce
  qui est changé ici reste, tant que le fichier ne change pas le même
  réglage ; s'il le change, c'est la valeur du fichier qui s'applique. Il
  ne se supprime qu'en le retirant du fichier. Son rythme (réglage
  **Silence**, ou **Ignorer** sur l'accueil) suit la même règle.
- Une **catégorie** se range et change d'icône ici comme les autres,
  sauf son nom, qui se modifie dans le fichier. Son icône et son ordre
  restent ceux choisis ici, tant que le fichier ne les change pas.
- Un **token** est en lecture seule : il se modifie dans le fichier. Il
  se **révoque** quand même ici, en urgence (un secret qui a fuité) : il
  reste révoqué jusqu'à ce que le fichier lui donne un nouveau secret, qui
  le réactive. Révoqué, il ne se supprime qu'en le retirant du fichier.

Les réglages de notification par appareil restent libres.

## Aperçu d'un message

**Réglages → Aperçu** montre un message avant de l'envoyer : on y colle
le JSON tel qu'un script l'envoie, et son rendu s'affiche à côté, à
chaque modification. Le serveur le vérifie comme à l'envoi, mais rien
n'est enregistré ni notifié.

- **Format** : **Héraut** (`POST /api/v1/messages`) ou **Webhook Discord**.
  Le texte reste le même quand on change de format : il est revérifié
  dans l'autre, pour comparer. Il est gardé dans ce navigateur.
- **Envoyé par** : un token de ce format, dont les valeurs par défaut
  (expéditeur, avatar, priorité, tonalité) et le salon s'appliquent comme
  à l'envoi ; un salon que le token ne peut pas viser est signalé. Le
  token n'envoie rien.
- Sous l'éditeur, **Exemple** remplit un éditeur vide,
  **Formater** réindente le JSON et **Vider** l'efface, après un second
  clic sur **Confirmer** (un clic ailleurs annule).

À côté de ces boutons, une ligne donne **Message valide**, ou l'erreur
que l'API renverrait, dans la langue de l'interface, avec le champ en
cause (le dernier rendu valide reste affiché, grisé). L'API elle-même
répond en anglais. Au-dessus du rendu, à droite, figure le salon du
token ; dessous sont listés les **champs ignorés**, que Héraut ne lit
pas : une faute de frappe s'y voit.

L'éditeur colore le JSON (clés, textes, nombres) et s'agrandit avec le texte jusqu'au bas de la fenêtre, puis défile.
Agrandi à la main, il garde sa taille.

L'aperçu ne montre pas tout :

- les images distantes ne s'affichent pas : Héraut les télécharge à
  l'envoi ;
- un message de fil (`thread_key`) remplacera, à l'envoi, le message
  précédent de ce fil ;
- avec `tone=auto`, la tonalité succès ne s'applique qu'à l'envoi, s'il
  résout une alerte de son fil ;
- les paramètres d'URL du webhook Discord (`?tone=`, `?thread=`…) ne
  sont pas pris en compte.

## Appareils

**Réglages → Appareils** liste les appareils qui ont une session : chaque
navigateur connecté, chaque app Android appairée, avec leur dernière
activité et leur façon de recevoir les notifications.

- **Renommer** un appareil, pour le reconnaître dans la liste.
- **Révoquer** un appareil : sa session est fermée et il ne reçoit plus
  rien, tout de suite. Pratique pour un téléphone perdu.

C'est aussi là que se télécharge et s'appaire l'app Android.

Quand un mot de passe est défini, la carte **Mot de passe**, en bas, le
change : saisir l'actuel, puis le nouveau (8 caractères au moins). Les
autres navigateurs sont déconnectés ; celui-ci reste, comme l'app
Android, appairée à part.

## Apparence

**Réglages → Apparence** règle l'interface de cet appareil, tout de suite
et sans rien changer aux autres :

- **Thème** : automatique (comme le navigateur, ou le téléphone dans
  l'app), sombre ou clair ;
- **Couleur d'accent**, celle des liens, des boutons et de la sélection :
  neutre, émeraude, indigo, violet ou fuchsia. Chacune a une teinte pour
  le thème sombre et une pour le clair, lisibles sur leur fond ;
- **Langue** : automatique (celle du navigateur, ou du téléphone dans
  l'app : français s'il est en français, anglais sinon), English ou
  Français. Les notifications push de l'appareil suivent ce choix ;
- **Heure** : automatique (le format de la région du système, quelle que
  soit la langue), 24 h ou 12 h (« 2:05 PM ») ;
- **Densité** : compacte, normale ou aérée, l'espace entre les messages
  et dans leurs cartes ;
- **Taille du texte**, de toute l'interface : petit, normal ou grand ;
- **Couleurs des tonalités** (succès, info, avertissement, erreur et
  urgent) : la teinte des messages, leurs badges « Urgent » et
  « Résolu », les pastilles de l'accueil et de l'aperçu, les badges de
  non-lus orange et rouges, et les filtres de la recherche. Le reste de
  l'interface (boutons, état de la connexion) garde ses couleurs. Chaque
  thème a les siennes : on règle celles du thème affiché (changer de
  **Thème** pour régler l'autre). Une couleur peu lisible sur le fond
  du thème (contraste sous 4,5:1) est signalée.

Un aperçu montre l'effet au fur et à mesure. Ces choix sont gardés par
le navigateur (ou l'app) ; **Tout remettre par défaut** les efface
(sauf la langue et l'heure).

## Notifications

**Réglages → Notifications**.

### Le mode de chaque salon

Chaque appareil a, pour chaque salon, un mode qui décide de ses
notifications :

| Mode | Effet |
|---|---|
| Normal | Notifie selon la priorité du message |
| Silencieux | Notification discrète, sauf pour les messages urgents |
| Muet | Aucune notification, et le badge de non-lus est masqué |

Le mode par défaut vient du salon ; tu le changes ici pour cet appareil,
ou pour un autre appareil choisi dans la liste. La **cloche** de
l'en-tête d'un salon montre le mode de cet appareil et le change aussi. Par exemple : un salon
`backups` muet sur le téléphone mais normal sur l'ordinateur.

Croisé avec la [priorité](sending-messages.md#priorité) du message :

| | `silent` | `normal` | `urgent` |
|---|---|---|---|
| **Normal** | discrète | ordinaire | urgente |
| **Silencieux** | discrète | discrète | urgente |
| **Muet** | rien | rien | rien |

### Le mode d'un fil

Un [fil](#lire-les-messages) peut être rendu **silencieux** ou **muet** à
part : une sauvegarde qui échoue toutes les nuits pour une raison connue
ne réveille plus personne, sans faire taire le reste du salon. La cloche
des actions d'un message du fil (au survol sur ordinateur, par un appui
long sur téléphone, ou en haut du fil ouvert) propose **Défaut**,
**Silencieux** ou **Muet**.

Le réglage vise les **messages à venir** du fil : ceux qui arriveront avec
la même clé (`thread_key`, ou celle que lit `thread_from`, voir
[messages liés](sending-messages.md#messages-liés)). C'est pourquoi la
cloche n'apparaît que sur les messages envoyés avec une clé : un message
isolé n'a pas de suite à reconnaître. Pour faire taire ces messages-là,
règle le salon, ou fais envoyer une clé par le script ou l'outil.

Ce réglage vaut pour **tous les appareils**, et il ne fait que calmer : le
plus discret du mode du salon et du mode du fil s'applique (un fil
silencieux dans un salon muet reste muet). Comme pour un salon, un
message urgent passe un fil silencieux, pas un fil muet. Les messages du
fil comptent toujours dans les non-lus. Le dernier message d'un fil
silencieux ou muet porte une petite cloche grise à côté de son heure.

Les fils réglés ainsi sont listés dans **Réglages → Salons**, à la
modification du salon (**Notifications des fils**), avec **Remettre par
défaut** pour les rendre à son mode.

Aucune notification n'est affichée tant qu'Héraut est ouvert à l'écran sur
cet appareil : les messages y arrivent en direct.

### Dans un navigateur : Web Push

La carte **Notifications push sur cet appareil** active les notifications
du navigateur.

1. **Activer les notifications**, puis accepter la demande du navigateur.
2. **Envoyer un test** pour vérifier.

Les notifications passent par le service push du navigateur (Google pour
Chrome, Mozilla pour Firefox), chiffrées de bout en bout : il voit qu'un
message passe, jamais son contenu. Le **contenu des notifications** se
règle :

- **Texte dans le push** : la notification s'affiche même si le réseau
  tombe juste après ;
- **Signal seul** : le push ne transporte rien, l'appareil va chercher le
  message au serveur.

Le service push garde les notifications jusqu'à 24 h quand le navigateur
est fermé. À l'arrivée, le navigateur demande au serveur où en est le
message : s'il a été lu, supprimé ou traité (bouton d'action) entre-temps,
sur un autre appareil par exemple, la notification ne s'affiche pas. Sans
réseau, elle s'affiche comme elle est arrivée.

Une notification déjà affichée se ferme d'elle-même quand son message est
lu ou traité ailleurs (le téléphone, un autre navigateur) : le serveur
envoie alors au navigateur un court push qui la ferme. Il ferme aussi les
notifications arrivées en retard qui n'ont pas pu être vérifiées.

**Mettre en pause** coupe les notifications de ce navigateur sans perdre
l'abonnement.

Sur iPhone, le push ne marche qu'une fois Héraut installé sur l'écran
d'accueil (voir ci-dessous).

### Installer l'application web (PWA)

Héraut s'installe comme une application, avec son icône et sa fenêtre :

- **Chrome, Edge** (ordinateur ou Android) : menu → *Installer Héraut*, ou
  *Ajouter à l'écran d'accueil* ;
- **Safari sur iPhone** : Partager → *Sur l'écran d'accueil*.

## App Android

L'app Android affiche Héraut en plein écran et reçoit les notifications
par sa propre connexion au serveur, sans services Google, même téléphone
en veille. Elle suit la langue du téléphone (anglais ou français).

### Installation

1. Sur le téléphone, dans un navigateur : **Réglages → Appareils →
   Télécharger l'app**, puis autorise l'installation depuis le navigateur.
2. Sur la même page, donne un nom au téléphone, puis **Générer un code**.
3. **Ouvrir dans l'app** remplit l'adresse du serveur et le code ; l'app
   affiche le serveur et demande confirmation avant d'appairer le
   téléphone (seule une adresse https est acceptée). Depuis un autre appareil, saisis-les à la main
   dans l'app. Le code ne sert qu'une fois et expire au bout de 10
   minutes.
4. Accepte les notifications, puis la **désactivation de l'optimisation de
   batterie** : sans elle, Android coupe la connexion en veille et les
   notifications arrivent en retard.

L'app ouvre ensuite directement les messages. L'appairage tient lieu de
connexion : l'app ne passe jamais par le fournisseur d'identité.

### Au quotidien

- Une notification ouvre le message dans l'app.
- Les [boutons](sending-messages.md#boutons) d'un message figurent
  sur sa notification : un appui lance l'action sans ouvrir l'app
  (téléphone verrouillé, Android 12 et plus demande d'abord de le
  déverrouiller), et la notification disparaît quand c'est fait. Un échec affiche une
  notification avec la raison, qui ouvre le message pour réessayer. Un
  bouton à confirmer ouvre le message, où tu confirmes.
- **Marquer comme lu**, sur la notification, marque le salon comme lu
  jusqu'à ce message : sa notification et celles, plus anciennes, du même
  salon disparaissent, sur tous les appareils. Android n'affiche que trois
  boutons : celui-ci n'apparaît que si le message en a deux au plus.
- Les liens des messages s'ouvrent dans le navigateur.
- Les réglages par salon de **Réglages → Notifications** s'appliquent à ce
  téléphone.
- Une notification permanente « Connexion au serveur » est exigée par
  Android pour garder la connexion ouverte. Tu peux la masquer dans les
  réglages de notification de l'app sans rien perdre.

### Réglages de l'app

Dans l'app, **Réglages → Notifications** commence par ses notifications :

- **Sons, vibrations et autorisation** ouvre directement les réglages
  Android des notifications de l'app. Android les range en trois
  catégories, *Urgent*, *Normal* et *Silencieux*, dont tu choisis le son,
  la vibration et l'affichage ;
- un avertissement si les notifications sont désactivées dans Android, ou
  si l'**optimisation de batterie** est encore active, avec un bouton pour
  la désactiver.

L'onglet **Réglages → App**, qui n'existe que dans l'app, montre :

- l'**état de la connexion** au serveur, le nom de l'appareil, l'adresse
  et la version du serveur ;
- la **version** de l'app et l'état des mises à jour, avec **Rechercher
  une mise à jour** pour vérifier tout de suite ;
- **Réglages Android de l'app** (autorisations, stockage…) ;
- **Déconnecter ce téléphone**, après confirmation : il est aussi révoqué
  sur le serveur, et l'app revient à l'écran d'appairage.

### Mises à jour

L'app se met à jour seule, depuis ton serveur. La première mise à jour
demande une confirmation ; les suivantes s'installent sans rien faire sur
Android 12 et plus.

### Si l'appareil est révoqué

Révoqué depuis **Réglages → Appareils**, le téléphone est prévenu par une
notification, et l'app revient à l'écran d'appairage. Un nouveau code
suffit pour le reconnecter. Seul un refus de Héraut lui-même a cet effet :
un 401 ou 403 venu d'un proxy ou d'une passerelle d'authentification
placée devant est traité comme une coupure passagère, et l'app continue
d'essayer.
