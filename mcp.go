package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The MCP server: `TubeShelf mcp` speaks the Model Context Protocol on
// stdin and stdout, so that an assistant reads and sorts the library the
// app shows. It writes the same file, which the open app reloads.

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcRes struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcErr         `json:"error,omitempty"`
}

type mcpServer struct {
	path string
	yt   *YouTube
	cr   *Coursera
}

func serveMCP(path string, in io.Reader, out io.Writer) error {
	srv := &mcpServer{path: path, yt: NewYouTube(), cr: NewCoursera()}
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req rpcReq
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			enc.Encode(rpcRes{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcErr{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue // a notification
		}
		res := rpcRes{JSONRPC: "2.0", ID: req.ID}
		result, err := srv.handle(req)
		if err != nil {
			var re *rpcErr
			if errors.As(err, &re) {
				res.Error = re
			} else {
				res.Error = &rpcErr{-32603, err.Error()}
			}
		} else {
			res.Result = result
		}
		if err := enc.Encode(res); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (e *rpcErr) Error() string { return e.Message }

func (srv *mcpServer) handle(req rpcReq) (any, error) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		version := p.ProtocolVersion
		if version == "" {
			version = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "tubeshelf", "version": "0.1.0"},
			"instructions": "TubeShelf trie les playlists YouTube de l'utilisateur, et ses cours et certificats Coursera, en spaces, dossiers (et sous-dossiers) et tags. " +
				"Commence par list_spaces et list_folders pour voir l'organisation, puis list_playlists. " +
				"Les dossiers se désignent par leur nom ou leur ID ; les sous-dossiers par leur chemin « Parent/Enfant ». " +
				"Le space actif est utilisé quand aucun n'est précisé ; « * » vaut tous les spaces pour list_playlists, up_next et stats. " +
				"Pour suivre un cours : list_videos (vidéos cochées, numérotées), set_watched (cocher par numéro ou jusqu'à un numéro), up_next (quoi regarder ensuite), stats (temps regardé) et get_video (de quoi parle une vidéo). " +
				"download_video télécharge des vidéos YouTube sur le Mac (dans Vidéos) ; list_videos marque celles qui y sont. " +
				"refresh_playlists va rechercher les infos d'une playlist dont le titre n'est pas venu ou qui a changé. " +
				"set_reminder programme un rappel : l'app envoie une notification quand rien n'a été coché dans une playlist ou un cours depuis N jours.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": mcpTools}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcErr{-32602, "invalid params"}
		}
		text, err := srv.call(p.Name, p.Arguments)
		if err != nil {
			return map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true}, nil
		}
		return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}, nil
	}
	return nil, &rpcErr{-32601, "method not found: " + req.Method}
}

// ── Tools ───────────────────────────────────────────────────────────────

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

var (
	pSpace    = map[string]any{"type": "string", "description": "Nom ou ID du space ; le space actif par défaut"}
	pIDs      = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "IDs des playlists (voir list_playlists)"}
	pSpaceAll = map[string]any{"type": "string", "description": "Nom ou ID du space ; « * » pour tous ; le space actif par défaut"}
	pFolder   = map[string]any{"type": "string", "description": "Dossier : nom, chemin « Parent/Enfant » ou ID ; vide pour « Non triées »"}
	pStrings  = func(desc string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
	}
)

var mcpTools = []map[string]any{
	{"name": "list_spaces", "description": "Liste les spaces, avec le nombre de playlists et de dossiers de chacun.", "inputSchema": schema(map[string]any{})},
	{"name": "list_folders", "description": "Liste l'arbre des dossiers d'un space, avec le nombre de playlists dans chacun.", "inputSchema": schema(map[string]any{"space": pSpace})},
	{"name": "list_playlists", "description": "Liste les playlists d'un space, ou de tous, avec filtres optionnels.", "inputSchema": schema(map[string]any{
		"space":  pSpaceAll,
		"folder": map[string]any{"type": "string", "description": "Ne garder que ce dossier (nom, chemin ou ID) ; « unsorted » pour les non triées"},
		"tag":    map[string]any{"type": "string"},
		"query":  map[string]any{"type": "string", "description": "Mots à chercher dans le titre et la chaîne"},
		"pinned": map[string]any{"type": "boolean"},
		"done":   map[string]any{"type": "boolean", "description": "true : terminées seulement ; false : pas terminées"},
	})},
	{"name": "list_videos", "description": "Liste les vidéos d'une playlist (ou les leçons d'un cours Coursera, les cours d'un certificat), dans l'ordre, avec celles cochées comme regardées et la prochaine à voir. Va les chercher sur YouTube ou Coursera si l'app ne les a pas encore.", "inputSchema": schema(map[string]any{
		"id":      map[string]any{"type": "string", "description": "ID de la playlist (voir list_playlists)"},
		"refresh": map[string]any{"type": "boolean", "description": "Les recharger depuis YouTube ou Coursera, en gardant les coches"},
		"space":   pSpace,
	}, "id")},
	{"name": "set_watched", "description": "Coche des vidéos d'une playlist comme regardées (ou les décoche), par leur numéro dans list_videos ou leur ID, ou toutes jusqu'à un numéro. Toutes cochées, la playlist est terminée.", "inputSchema": schema(map[string]any{
		"id":      map[string]any{"type": "string", "description": "ID de la playlist (voir list_playlists)"},
		"entries": pStrings("Numéros (comme dans list_videos) ou IDs des vidéos, leçons ou cours"),
		"upto":    map[string]any{"type": "integer", "description": "Toutes les vidéos de la première à celle-ci (son numéro)"},
		"watched": map[string]any{"type": "boolean", "description": "false pour décocher ; true par défaut"},
		"space":   pSpace,
	}, "id")},
	{"name": "refresh_playlists", "description": "Va rechercher sur YouTube ou Coursera les infos de playlists, vidéos ou cours : titre (sauf s'il a été renommé), chaîne, miniature, nombre de vidéos. Pour celles dont le titre n'est jamais venu (erreur réseau) ou qui ont changé. Avec videos, recharge aussi leurs vidéos en gardant les coches.", "inputSchema": schema(map[string]any{
		"ids":    pIDs,
		"videos": map[string]any{"type": "boolean", "description": "Recharger aussi la liste des vidéos"},
		"space":  pSpace,
	}, "ids")},
	{"name": "download_video", "description": "Télécharge sur le Mac, dans Vidéos (~/Movies), des vidéos d'une playlist YouTube avec leurs sous-titres, via ytpl : par leur numéro dans list_videos ou leur ID, ou les N prochaines pas encore vues. YouTube seulement, pas Coursera. Le téléchargement se fait en arrière-plan ; celles déjà sur le Mac sont signalées et pas re-téléchargées. Dans l'app, elles se lisent alors depuis le Mac.", "inputSchema": schema(map[string]any{
		"id":      map[string]any{"type": "string", "description": "ID de la playlist ou de la vidéo (voir list_playlists)"},
		"entries": pStrings("Numéros (comme dans list_videos) ou IDs des vidéos"),
		"next":    map[string]any{"type": "integer", "description": "Les N prochaines vidéos pas encore cochées"},
		"space":   pSpace,
	}, "id")},
	{"name": "up_next", "description": "Ce qui vient ensuite : la prochaine vidéo de chaque playlist ou cours pas terminé, ceux avancés le plus récemment d'abord, comme l'accueil de l'app.", "inputSchema": schema(map[string]any{
		"limit": map[string]any{"type": "integer", "description": "Combien au plus ; 10 par défaut"},
		"space": pSpaceAll,
	})},
	{"name": "stats", "description": "Ce qui a été regardé : vidéos cochées, temps regardé et temps restant, par youtubeur, tag ou playlist ; sur une période, avec le détail par jour.", "inputSchema": schema(map[string]any{
		"by":    map[string]any{"type": "string", "enum": []string{"channel", "tag", "playlist"}, "description": "Regrouper par youtubeur (défaut), tag ou playlist"},
		"days":  map[string]any{"type": "integer", "description": "Seulement les coches des N derniers jours (les coches d'avant les dates ne comptent alors pas)"},
		"space": pSpaceAll,
	})},
	{"name": "get_video", "description": "Ce que dit la page d'une vidéo YouTube : titre, chaîne, durée, date, description et chapitres. Pour savoir de quoi parle une leçon.", "inputSchema": schema(map[string]any{
		"video": map[string]any{"type": "string", "description": "Lien ou ID de la vidéo (voir list_videos)"},
	}, "video")},
	{"name": "add_playlists", "description": "Ajoute des playlists ou vidéos YouTube par leurs liens (ou une chaîne @pseudo pour importer toutes ses playlists), ou des cours (coursera.org/learn/…) et certificats Coursera (/professional-certificates/…, /specializations/…), en récupérant titre, miniature et chaîne ou partenaire.", "inputSchema": schema(map[string]any{
		"urls": pStrings("Liens YouTube ou Coursera"), "folder": pFolder, "tags": pStrings("Tags à leur donner"), "space": pSpace,
	}, "urls")},
	{"name": "move_playlists", "description": "Déplace des playlists dans un dossier.", "inputSchema": schema(map[string]any{"ids": pIDs, "folder": pFolder, "space": pSpace}, "ids")},
	{"name": "create_folder", "description": "Crée un dossier, éventuellement dans un autre. Renvoie son ID.", "inputSchema": schema(map[string]any{
		"name":   map[string]any{"type": "string", "description": "Nom du dossier"},
		"parent": pFolder,
		"color":  map[string]any{"type": "string", "enum": folderColorNames},
		"space":  pSpace,
	}, "name")},
	{"name": "update_folder", "description": "Renomme, recolore ou déplace un dossier.", "inputSchema": schema(map[string]any{
		"folder": pFolder, "name": map[string]any{"type": "string"}, "color": map[string]any{"type": "string", "enum": folderColorNames},
		"parent": map[string]any{"type": "string", "description": "Nouveau parent ; « / » pour la racine"}, "space": pSpace,
	}, "folder")},
	{"name": "delete_folder", "description": "Supprime un dossier et ses sous-dossiers ; leurs playlists remontent dans le dossier parent.", "inputSchema": schema(map[string]any{"folder": pFolder, "space": pSpace}, "folder")},
	{"name": "tag_playlists", "description": "Ajoute et/ou retire des tags à des playlists.", "inputSchema": schema(map[string]any{"ids": pIDs, "add": pStrings("Tags à ajouter"), "remove": pStrings("Tags à retirer"), "space": pSpace}, "ids")},
	{"name": "set_pinned", "description": "Épingle ou désépingle des playlists.", "inputSchema": schema(map[string]any{"ids": pIDs, "pinned": map[string]any{"type": "boolean"}, "space": pSpace}, "ids", "pinned")},
	{"name": "set_reminder", "description": "Programme un rappel sur des playlists ou cours : quand rien n'y a été coché depuis every jours, l'app TubeShelf envoie une notification à partir de l'heure donnée, une par jour au plus, tant qu'elle est ouverte. Un cours jamais commencé compte depuis la pose du rappel. every 0 retire le rappel.", "inputSchema": schema(map[string]any{
		"ids":   pIDs,
		"every": map[string]any{"type": "integer", "description": "Tous les N jours (1 : chaque jour, 7 : chaque semaine) ; 0 pour retirer le rappel"},
		"time":  map[string]any{"type": "string", "description": "Heure à partir de laquelle le rappel vient, « 18:00 » ; par défaut celle du rappel déjà posé, sinon 18:00"},
		"space": pSpace,
	}, "ids", "every")},
	{"name": "set_done", "description": "Marque des playlists comme terminées (regardées jusqu'au bout) ou non.", "inputSchema": schema(map[string]any{"ids": pIDs, "done": map[string]any{"type": "boolean"}, "space": pSpace}, "ids", "done")},
	{"name": "rename_tag", "description": "Renomme un tag sur toutes les playlists du space (« java » → « Java »). Si le nouveau nom existe déjà, les deux tags sont fusionnés.", "inputSchema": schema(map[string]any{
		"from": map[string]any{"type": "string", "description": "Tag actuel"}, "to": map[string]any{"type": "string", "description": "Nouveau nom"}, "space": pSpace,
	}, "from", "to")},
	{"name": "reorder_playlists", "description": "Change l'ordre manuel des playlists : place celles de ids, dans cet ordre, juste avant ou juste après une autre, ou en tête si aucune n'est donnée. L'ordre vaut partout (dossiers, tags, épinglées) et se voit avec le tri « Manuel ».", "inputSchema": schema(map[string]any{
		"ids":    pIDs,
		"before": map[string]any{"type": "string", "description": "ID de la playlist devant laquelle les placer"},
		"after":  map[string]any{"type": "string", "description": "ID de la playlist après laquelle les placer"},
		"space":  pSpace,
	}, "ids")},
	{"name": "rename_playlist", "description": "Donne un titre personnalisé à une playlist.", "inputSchema": schema(map[string]any{"id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"}, "space": pSpace}, "id", "title")},
	{"name": "delete_playlists", "description": "Retire des playlists de la bibliothèque (rien n'est supprimé sur YouTube).", "inputSchema": schema(map[string]any{"ids": pIDs, "space": pSpace}, "ids")},
	{"name": "create_space", "description": "Crée un space.", "inputSchema": schema(map[string]any{"name": map[string]any{"type": "string"}}, "name")},
	{"name": "rename_space", "description": "Renomme un space.", "inputSchema": schema(map[string]any{
		"space": map[string]any{"type": "string", "description": "Nom ou ID du space à renommer"},
		"name":  map[string]any{"type": "string", "description": "Nouveau nom"},
	}, "space", "name")},
}

type toolArgs struct {
	Space   string   `json:"space"`
	Folder  *string  `json:"folder"`
	Tag     string   `json:"tag"`
	Query   string   `json:"query"`
	Pinned  *bool    `json:"pinned"`
	Done    *bool    `json:"done"`
	URLs    []string `json:"urls"`
	Tags    []string `json:"tags"`
	IDs     []string `json:"ids"`
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Name    string   `json:"name"`
	Emoji   string   `json:"emoji"`
	Parent  *string  `json:"parent"`
	Color   string   `json:"color"`
	Add     []string `json:"add"`
	Remove  []string `json:"remove"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Before  string   `json:"before"`
	After   string   `json:"after"`
	Refresh bool     `json:"refresh"`
	Entries []string `json:"entries"`
	Upto    int      `json:"upto"`
	Next    int      `json:"next"`
	Videos  bool     `json:"videos"`
	Watched *bool    `json:"watched"`
	Limit   int      `json:"limit"`
	By      string   `json:"by"`
	Days    int      `json:"days"`
	Video   string   `json:"video"`
	Every   *int     `json:"every"`
	Time    string   `json:"time"`
}

func (srv *mcpServer) call(name string, raw json.RawMessage) (string, error) {
	var a toolArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &a); err != nil {
			return "", fmt.Errorf("arguments invalides : %v", err)
		}
	}
	lib := loadLibrary(srv.path)
	spaces := lib.Spaces
	var sp *Space
	if a.Space == "*" {
		switch name {
		case "list_playlists":
			var b strings.Builder
			for _, s := range lib.Spaces {
				one := a
				one.Space = s.ID
				raw, _ := json.Marshal(one)
				text, err := srv.call(name, raw)
				if err != nil {
					return "", err
				}
				b.WriteString(text)
			}
			return b.String(), nil
		case "up_next", "stats":
		default:
			return "", errors.New("« * » (tous les spaces) ne vaut que pour list_playlists, up_next et stats")
		}
	} else {
		var err error
		if sp, err = findSpace(lib, a.Space); err != nil {
			return "", err
		}
		spaces = []*Space{sp}
	}
	write := func(msg string) (string, error) {
		if err := lib.save(srv.path); err != nil {
			return "", err
		}
		return msg, nil
	}
	switch name {
	case "list_spaces":
		var b strings.Builder
		for _, s := range lib.Spaces {
			active := ""
			if s.ID == lib.Active {
				active = " (actif)"
			}
			fmt.Fprintf(&b, "- %s%s — %d playlists, %d dossiers [id %s]\n", s.Name, active, len(s.Items), len(s.Folders), s.ID)
		}
		return b.String(), nil

	case "list_folders":
		var b strings.Builder
		fmt.Fprintf(&b, "Space %s\n", sp.Name)
		n := 0
		for _, it := range sp.Items {
			if it.Folder == "" {
				n++
			}
		}
		fmt.Fprintf(&b, "- Non triées (%d)\n", n)
		var walk func(parent string, depth int)
		walk = func(parent string, depth int) {
			for _, f := range sp.children(parent) {
				fmt.Fprintf(&b, "%s- %s%s (%d, %s) [id %s]\n", strings.Repeat("  ", depth), emojiPrefix(f.Emoji), f.Name, sp.count(f.ID), folderColorNames[min(f.Color, len(folderColorNames)-1)], f.ID)
				walk(f.ID, depth+1)
			}
		}
		walk("", 0)
		return b.String(), nil

	case "list_playlists":
		folder := ""
		if a.Folder != nil && *a.Folder != "" && !strings.EqualFold(*a.Folder, "unsorted") {
			f, err := findFolder(sp, *a.Folder)
			if err != nil {
				return "", err
			}
			folder = f.ID
		}
		q := strings.Fields(strings.ToLower(a.Query))
		var b strings.Builder
		count := 0
		for _, it := range sp.Items {
			switch {
			case a.Folder != nil && strings.EqualFold(*a.Folder, "unsorted") && it.Folder != "":
				continue
			case folder != "" && it.Folder != folder:
				continue
			case a.Tag != "" && !it.hasTag(strings.TrimPrefix(a.Tag, "#")):
				continue
			case a.Pinned != nil && it.Pinned != *a.Pinned:
				continue
			case a.Done != nil && it.Done != *a.Done:
				continue
			}
			hay := strings.ToLower(it.DisplayTitle() + " " + it.Channel)
			if slices.ContainsFunc(q, func(w string) bool { return !strings.Contains(hay, w) }) {
				continue
			}
			count++
			fmt.Fprintf(&b, "- [%s] %s — %s", it.ID, it.DisplayTitle(), orDash(it.Channel))
			switch {
			case isCoursera(it.Kind):
				fmt.Fprintf(&b, " · %s Coursera", strings.ToLower(countLabel(Item{Kind: it.Kind}, false)))
				if it.Count > 0 {
					b.WriteString(", " + countLabel(*it, false))
				}
			case it.Count > 0:
				fmt.Fprintf(&b, " · %d vidéos", it.Count)
			}
			if done, total := sp.progress(it.ID); done > 0 {
				fmt.Fprintf(&b, " · %d/%d faits", done, total)
			}
			fmt.Fprintf(&b, " · dossier : %s", folderPath(sp, it.Folder))
			if tags := it.TagList(); len(tags) > 0 {
				fmt.Fprintf(&b, " · #%s", strings.Join(tags, " #"))
			}
			if it.Pinned {
				b.WriteString(" · épinglée")
			}
			if it.Done {
				b.WriteString(" · terminée")
			}
			if it.Remind.Every > 0 {
				b.WriteString(" · rappel : " + strings.ToLower(it.Remind.String()))
			}
			if it.Err != "" {
				b.WriteString(" · " + it.Err)
			}
			fmt.Fprintf(&b, " · %s\n", it.URL())
		}
		return fmt.Sprintf("%d playlists dans %s\n%s", count, sp.Name, b.String()), nil

	case "list_videos":
		sp, it, err := srv.trackedItem(lib, a.Space, a.ID, a.Refresh)
		if err != nil {
			return "", err
		}
		return listVideos(sp, it), nil

	case "set_watched":
		sp, it, err := srv.trackedItem(lib, a.Space, a.ID, false)
		if err != nil {
			return "", err
		}
		entries := sp.entryList(it)
		var keys []string
		for n := 1; n <= min(a.Upto, len(entries)); n++ {
			keys = append(keys, entries[n-1].Key)
		}
		for _, e := range a.Entries {
			k, err := entryKey(entries, e)
			if err != nil {
				return "", err
			}
			keys = append(keys, k)
		}
		if len(keys) == 0 {
			return "", errors.New("il faut entries ou upto")
		}
		on := a.Watched == nil || *a.Watched
		finished := sp.setWatched(it.ID, keys, on, time.Now())
		if err := lib.save(srv.path); err != nil {
			return "", err
		}
		verb := "cochée(s)"
		if !on {
			verb = "décochée(s)"
		}
		done, total := sp.progress(it.ID)
		msg := fmt.Sprintf("%d %s dans %s · %d/%d faits", len(keys), verb, it.DisplayTitle(), done, total)
		if finished {
			msg += " · " + finishedLabel(it.Kind) + " !"
		} else if n, e, ok := nextEntry(sp, it, entries); ok {
			msg += fmt.Sprintf("\nProchaine : %d. %s · %s", n, e.Title, e.URL)
		}
		return msg, nil

	case "download_video":
		return srv.downloadVideos(lib, a)

	case "refresh_playlists":
		return srv.refreshPlaylists(lib, a)

	case "up_next":
		limit := a.Limit
		if limit <= 0 {
			limit = 10
		}
		return upNextText(spaces, limit, a.Space == "*"), nil

	case "stats":
		return statsText(spaces, a.By, a.Days, time.Now())

	case "get_video":
		id, ok := videoID(a.Video)
		if !ok {
			return "", errors.New("il faut un lien ou un ID de vidéo YouTube")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		v, err := srv.yt.Video(ctx, id)
		if err != nil {
			if errors.Is(err, ErrUnavailable) {
				return "", errors.New("vidéo privée ou introuvable")
			}
			return "", err
		}
		return videoText(v), nil

	case "add_playlists":
		folder := ""
		if a.Folder != nil && *a.Folder != "" {
			f, err := findFolder(sp, *a.Folder)
			if err != nil {
				return "", err
			}
			folder = f.ID
		}
		var refs []Ref
		for _, u := range a.URLs {
			refs = append(refs, ParseRefs(u)...)
		}
		if len(refs) == 0 {
			return "", errors.New("aucun lien YouTube ou Coursera reconnu")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var expanded []Ref
		for _, r := range refs {
			if r.Kind != KindChannel {
				expanded = append(expanded, r)
				continue
			}
			ids, err := srv.yt.ChannelPlaylists(ctx, r.ID)
			if err != nil {
				return "", fmt.Errorf("%s : %v", r.ID, err)
			}
			for _, id := range ids {
				expanded = append(expanded, Ref{KindPlaylist, id})
			}
		}
		type result struct {
			m   Meta
			err error
		}
		results := make([]result, len(expanded))
		done := make(chan struct{})
		for i, r := range expanded {
			go func() {
				m, err := fetchRef(ctx, srv.yt, srv.cr, r)
				results[i] = result{m, err}
				done <- struct{}{}
			}()
		}
		for range expanded {
			<-done
		}
		// Read again: the app may have written while YouTube answered.
		lib = loadLibrary(srv.path)
		sp, _ = findSpace(lib, a.Space)
		var b strings.Builder
		order := sp.maxOrder()
		added := 0
		for i, r := range expanded {
			if old := sp.has(r.Kind, r.ID); old != nil {
				// One whose title never came, as YouTube did not answer,
				// takes it now.
				if m, err := results[i].m, results[i].err; (old.Err != "" || old.Title == "") && err == nil && m.Title != "" {
					applyMeta(sp, old, m)
					old.Tags = joinTags(append(splitTags(old.Tags), a.Tags...))
					fmt.Fprintf(&b, "- récupérée : %s — %s [%s]\n", old.DisplayTitle(), orDash(old.Channel), old.ID)
					continue
				}
				fmt.Fprintf(&b, "- déjà là : %s [%s]\n", old.DisplayTitle(), old.ID)
				continue
			}
			order++
			it := &Item{ID: newID(), Kind: r.Kind, YTID: r.ID, Folder: folder, Added: time.Now(), Order: order, Tags: joinTags(a.Tags)}
			m, err := results[i].m, results[i].err
			if err != nil {
				it.Err = "Playlist privée ou introuvable"
				if isCoursera(r.Kind) {
					it.Err = "Introuvable sur Coursera"
				}
				if !errors.Is(err, ErrUnavailable) {
					it.Err = err.Error()
				}
			} else {
				sp.keepOutline(it.ID, m.Outline)
			}
			it.Title, it.Channel, it.ChannelURL, it.Avatar, it.Thumb, it.Count = m.Title, m.Channel, m.ChannelURL, m.Avatar, m.Thumb, m.Count
			sp.Items = append(sp.Items, it)
			added++
			fmt.Fprintf(&b, "- ajoutée : %s — %s [%s]", it.DisplayTitle(), orDash(it.Channel), it.ID)
			if it.Err != "" {
				b.WriteString(" (" + it.Err + ")")
			}
			b.WriteString("\n")
		}
		return write(fmt.Sprintf("%d ajoutée(s) dans %s :\n%s", added, folderPath(sp, folder), b.String()))

	case "move_playlists":
		folder := ""
		if a.Folder != nil && *a.Folder != "" && !strings.EqualFold(*a.Folder, "unsorted") {
			f, err := findFolder(sp, *a.Folder)
			if err != nil {
				return "", err
			}
			folder = f.ID
		}
		n, err := eachItem(sp, a.IDs, func(it *Item) { it.Folder = folder })
		if err != nil {
			return "", err
		}
		return write(fmt.Sprintf("%d playlist(s) déplacée(s) vers %s", n, folderPath(sp, folder)))

	case "create_folder":
		if strings.TrimSpace(a.Name) == "" {
			return "", errors.New("il faut un nom")
		}
		parent := ""
		if a.Parent != nil && *a.Parent != "" && *a.Parent != "/" {
			f, err := findFolder(sp, *a.Parent)
			if err != nil {
				return "", err
			}
			parent = f.ID
		}
		f := &Folder{ID: newID(), Parent: parent, Color: 6, Created: time.Now(), Order: float64(len(sp.children(parent)))}
		f.Name = noEmoji(strings.TrimSpace(a.Name))
		for _, old := range sp.children(parent) {
			if strings.EqualFold(old.Name, f.Name) {
				return fmt.Sprintf("Le dossier « %s » existe déjà [id %s]", folderPath(sp, old.ID), old.ID), nil
			}
		}
		if a.Color != "" {
			f.Color = colorIndex(a.Color)
		}
		sp.Folders = append(sp.Folders, f)
		return write(fmt.Sprintf("Dossier « %s » créé [id %s]", folderPath(sp, f.ID), f.ID))

	case "update_folder":
		if a.Folder == nil {
			return "", errors.New("il faut un dossier")
		}
		f, err := findFolder(sp, *a.Folder)
		if err != nil {
			return "", err
		}
		if a.Name != "" {
			f.Name = noEmoji(strings.TrimSpace(a.Name))
		}
		if a.Color != "" {
			f.Color = colorIndex(a.Color)
		}
		if a.Parent != nil {
			parent := ""
			if *a.Parent != "" && *a.Parent != "/" {
				p, err := findFolder(sp, *a.Parent)
				if err != nil {
					return "", err
				}
				parent = p.ID
			}
			if sp.descendants(f.ID)[parent] {
				return "", errors.New("un dossier ne peut pas aller dans lui-même")
			}
			f.Parent = parent
		}
		return write("Dossier mis à jour : " + folderPath(sp, f.ID))

	case "delete_folder":
		if a.Folder == nil {
			return "", errors.New("il faut un dossier")
		}
		f, err := findFolder(sp, *a.Folder)
		if err != nil {
			return "", err
		}
		sp.deleteFolder(f.ID)
		return write("Dossier « " + f.Name + " » supprimé")

	case "tag_playlists":
		n, err := eachItem(sp, a.IDs, func(it *Item) {
			tags := append(it.TagList(), a.Add...)
			tags = slices.DeleteFunc(tags, func(t string) bool {
				return slices.ContainsFunc(a.Remove, func(r string) bool { return strings.EqualFold(strings.TrimPrefix(r, "#"), t) })
			})
			it.Tags = joinTags(tags)
		})
		if err != nil {
			return "", err
		}
		return write(fmt.Sprintf("Tags mis à jour sur %d playlist(s)", n))

	case "set_pinned":
		if a.Pinned == nil {
			return "", errors.New("il faut pinned")
		}
		n, err := eachItem(sp, a.IDs, func(it *Item) {
			if it.Pinned != *a.Pinned {
				it.Pinned, it.PinnedAt = *a.Pinned, time.Now()
			}
		})
		if err != nil {
			return "", err
		}
		return write(fmt.Sprintf("%d playlist(s) mise(s) à jour", n))

	case "set_done":
		if a.Done == nil {
			return "", errors.New("il faut done")
		}
		n, err := eachItem(sp, a.IDs, func(it *Item) {
			if it.Done != *a.Done {
				it.Done, it.DoneAt = *a.Done, time.Now()
			}
		})
		if err != nil {
			return "", err
		}
		return write(fmt.Sprintf("%d playlist(s) mise(s) à jour", n))

	case "set_reminder":
		if a.Every == nil || *a.Every < 0 || *a.Every > 365 {
			return "", errors.New("il faut every, de 0 à 365 jours")
		}
		hour, minute, own := remindHour, 0, a.Time != ""
		if own {
			var err error
			if hour, minute, err = parseClock(a.Time); err != nil {
				return "", err
			}
		}
		var r Reminder
		n, err := eachItem(sp, a.IDs, func(it *Item) {
			h, m := hour, minute
			if !own && it.Remind.Every > 0 {
				h, m = it.Remind.Hour, it.Remind.Minute
			}
			it.setReminder(*a.Every, h, m, time.Now())
			r = it.Remind
		})
		if err != nil {
			return "", err
		}
		if *a.Every == 0 {
			return write(fmt.Sprintf("Rappel retiré de %d playlist(s)", n))
		}
		return write(fmt.Sprintf("Rappel posé sur %d playlist(s) : %s. Les notifications viennent tant que l'app TubeShelf est ouverte.", n, strings.ToLower(r.String())))

	case "rename_tag":
		from, to := strings.TrimSpace(strings.TrimPrefix(a.From, "#")), strings.TrimSpace(strings.TrimPrefix(a.To, "#"))
		if from == "" || to == "" {
			return "", errors.New("il faut from et to")
		}
		n := sp.renameTag(from, to)
		if n == 0 && !slices.ContainsFunc(sp.Tags, func(t string) bool { return strings.EqualFold(t, to) }) {
			return "", fmt.Errorf("pas de tag %q", from)
		}
		return write(fmt.Sprintf("Tag « %s » renommé en « %s » sur %d playlist(s)", from, to, n))

	case "reorder_playlists":
		if a.Before != "" && a.After != "" {
			return "", errors.New("before ou after, pas les deux")
		}
		if err := sp.reorder(a.IDs, a.Before, a.After); err != nil {
			return "", err
		}
		return write(fmt.Sprintf("%d playlist(s) replacée(s) ; l'ordre se voit avec le tri « Manuel »", len(a.IDs)))

	case "rename_playlist":
		it := sp.item(a.ID)
		if it == nil {
			return "", fmt.Errorf("pas de playlist %q", a.ID)
		}
		it.Title, it.OwnTitle = a.Title, true
		return write("Renommée : " + a.Title)

	case "delete_playlists":
		gone := map[string]bool{}
		for _, id := range a.IDs {
			if sp.item(id) == nil {
				return "", fmt.Errorf("pas de playlist %q", id)
			}
			gone[id] = true
		}
		sp.Items = slices.DeleteFunc(sp.Items, func(it *Item) bool { return gone[it.ID] })
		return write(fmt.Sprintf("%d playlist(s) retirée(s)", len(gone)))

	case "rename_space":
		name := noEmoji(strings.TrimSpace(a.Name))
		if name == "" {
			return "", errors.New("il faut un nom")
		}
		old := sp.Name
		sp.Name = name
		return write(fmt.Sprintf("Space « %s » renommé en « %s » [id %s]", old, sp.Name, sp.ID))

	case "create_space":
		if strings.TrimSpace(a.Name) == "" {
			return "", errors.New("il faut un nom")
		}
		s := &Space{ID: newID(), Name: noEmoji(strings.TrimSpace(a.Name)), Color: len(lib.Spaces) % len(folderColors)}
		lib.Spaces = append(lib.Spaces, s)
		return write(fmt.Sprintf("Space « %s » créé [id %s]", s.Name, s.ID))
	}
	return "", fmt.Errorf("outil inconnu : %s", name)
}

// fetchTrack fetches an item's videos, or a course's or a program's
// outline, and keeps them in the library with what was checked.
func (srv *mcpServer) fetchTrack(it *Item) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var videos []Video
	var outline *Track
	if isCoursera(it.Kind) {
		m, err := fetchRef(ctx, srv.yt, srv.cr, Ref{it.Kind, it.YTID})
		if err != nil || m.Outline == nil || (len(m.Outline.Modules) == 0 && len(m.Outline.Courses) == 0) {
			return errors.New("impossible de charger le contenu sur Coursera")
		}
		outline = m.Outline
	} else {
		v, err := srv.yt.PlaylistVideos(ctx, it.YTID)
		if err != nil || len(v) == 0 {
			return errors.New("impossible de charger les vidéos sur YouTube")
		}
		videos = v
	}
	// Read again: the app may have written while YouTube answered.
	lib := loadLibrary(srv.path)
	for _, sp := range lib.Spaces {
		if sp.item(it.ID) == nil {
			continue
		}
		if outline != nil {
			sp.keepOutline(it.ID, outline)
			break
		}
		if sp.Tracks == nil {
			sp.Tracks = map[string]*Track{}
		}
		t := sp.Tracks[it.ID]
		if t == nil {
			t = &Track{}
			sp.Tracks[it.ID] = t
		}
		t.Videos, t.Fetched, t.Originals = videos, time.Now(), true
		break
	}
	return lib.save(srv.path)
}

// trackedItem finds an item, in the space named or else in any, with
// its videos, fetched when the app has none yet or when asked to.
func (srv *mcpServer) trackedItem(lib *Library, space, id string, refresh bool) (*Space, *Item, error) {
	sp, it, err := findItem(lib, space, id)
	if err != nil {
		return nil, nil, err
	}
	if it.Kind != KindPlaylist && !isCoursera(it.Kind) {
		return nil, nil, errors.New("c'est une vidéo seule, pas une playlist")
	}
	if t := sp.Tracks[it.ID]; !refresh && t != nil && len(t.entries()) > 0 {
		return sp, it, nil
	}
	if err := srv.fetchTrack(it); err != nil {
		return nil, nil, err
	}
	*lib = *loadLibrary(srv.path)
	return findItem(lib, sp.ID, id)
}

// findItem finds an item in the space named, or else in the active space
// then in the others.
func findItem(lib *Library, space, id string) (*Space, *Item, error) {
	spaces := []*Space{lib.space(lib.Active)}
	if space != "" {
		sp, err := findSpace(lib, space)
		if err != nil {
			return nil, nil, err
		}
		spaces = []*Space{sp}
	} else {
		for _, s := range lib.Spaces {
			if s.ID != lib.Active {
				spaces = append(spaces, s)
			}
		}
	}
	for _, sp := range spaces {
		if it := sp.item(id); it != nil {
			return sp, it, nil
		}
	}
	return nil, nil, fmt.Errorf("pas de playlist %q (voir list_playlists)", id)
}

// entry is what can be checked in an item: a video, a lesson, or a
// program's course whose modules are not known.
type entry struct {
	Key, Title, Type, Length, URL string
	Context                       string // the module, or the course and its module
}

// entryList is an item's entries in order, as Track.entries keys them:
// their numbers, from 1, are the same everywhere.
func (sp *Space) entryList(it *Item) []entry {
	t := sp.Tracks[it.ID]
	if t == nil {
		return nil
	}
	var out []entry
	for _, v := range t.Videos {
		out = append(out, entry{Key: v.ID, Title: v.Title, Type: lessonVideo, Length: v.Length, URL: "https://www.youtube.com/watch?v=" + v.ID + "&list=" + it.YTID})
	}
	lessons := func(course, context string, mods []Module, key func(string) string) {
		for _, m := range mods {
			ctx := m.Name
			if context != "" {
				ctx = context + " › " + m.Name
			}
			for _, l := range m.Items {
				out = append(out, entry{Key: key(l.ID), Title: l.Name, Type: l.Type, Length: l.Length, URL: lessonURL(course, l), Context: ctx})
			}
		}
	}
	lessons(it.YTID, "", t.Modules, func(id string) string { return id })
	for _, c := range t.Courses {
		if len(c.Modules) == 0 {
			out = append(out, entry{Key: c.Slug, Title: c.Name, Type: "cours", URL: Ref{KindCourse, c.Slug}.URL(), Context: c.Name})
			continue
		}
		lessons(c.Slug, c.Name, c.Modules, c.itemKey)
	}
	return out
}

// entryKey reads an entry given by its number or its key.
func entryKey(entries []entry, s string) (string, error) {
	s = strings.TrimSpace(strings.TrimPrefix(s, "#"))
	if n, err := strconv.Atoi(s); err == nil {
		if n < 1 || n > len(entries) {
			return "", fmt.Errorf("pas de numéro %d : il y en a %d", n, len(entries))
		}
		return entries[n-1].Key, nil
	}
	if id, ok := videoID(s); ok {
		s = id
	}
	for _, e := range entries {
		if e.Key == s {
			return e.Key, nil
		}
	}
	return "", fmt.Errorf("pas de vidéo %q dans cette playlist (voir list_videos)", s)
}

// nextEntry is the first entry not checked, and its number.
func nextEntry(sp *Space, it *Item, entries []entry) (int, entry, bool) {
	for i, e := range entries {
		if !sp.checked(it.ID, e.Key) {
			return i + 1, e, true
		}
	}
	return 0, entry{}, false
}

// listVideos writes an item's videos, lessons or courses, a check before
// each one watched, and which comes next.
func listVideos(sp *Space, it *Item) string {
	entries := sp.entryList(it)
	done, total := sp.progress(it.ID)
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s · %d/%d faits", it.DisplayTitle(), orDash(it.Channel), done, total)
	if it.Done {
		b.WriteString(" · terminée")
	}
	b.WriteString("\n")
	if n, e, ok := nextEntry(sp, it, entries); ok {
		fmt.Fprintf(&b, "Prochaine : %d. %s\n", n, e.Title)
	}
	t := sp.Tracks[it.ID]
	local := localVideos()
	context := ""
	for i, e := range entries {
		if e.Context != context {
			context = e.Context
			fmt.Fprintf(&b, "## %s\n", context)
		}
		mark := "[ ]"
		if sp.checked(it.ID, e.Key) {
			mark = "[x]"
		}
		title := e.Title
		var extra []string
		if e.Type != lessonVideo || len(t.Videos) == 0 {
			extra = append(extra, e.Type)
		}
		if e.Length != "" {
			extra = append(extra, e.Length)
		}
		if at := t.At[e.Key]; !at.IsZero() {
			extra = append(extra, "vue le "+at.Format("02/01/2006"))
		}
		if _, ok := local[e.Key]; ok {
			extra = append(extra, "sur le Mac")
		}
		if len(extra) > 0 {
			title += " (" + strings.Join(extra, ", ") + ")"
		}
		fmt.Fprintf(&b, "%d. %s %s · %s\n", i+1, mark, title, e.URL)
	}
	return b.String()
}

// upNextText writes what comes next in the spaces' items, as the home
// page orders it; the same playlist kept in two spaces shows once.
func upNextText(spaces []*Space, limit int, named bool) string {
	type next struct {
		nextUp
		sp *Space
	}
	var all []next
	for _, sp := range spaces {
		for _, x := range sp.upNext(len(sp.Items)) {
			all = append(all, next{x, sp})
		}
	}
	slices.SortStableFunc(all, func(x, y next) int { return cmpNext(x.nextUp, y.nextUp) })
	seen := map[string]bool{}
	var b strings.Builder
	n := 0
	for _, x := range all {
		key := x.Item.Kind + ":" + x.Item.YTID
		if seen[key] || n == limit {
			continue
		}
		seen[key] = true
		n++
		pos := slices.Index(x.sp.Tracks[x.Item.ID].entries(), x.Key) + 1
		fmt.Fprintf(&b, "- [%s] %s — %s · %d/%d faits", x.Item.ID, x.Item.DisplayTitle(), orDash(x.Item.Channel), x.Done, x.Total)
		if !x.Last.IsZero() {
			fmt.Fprintf(&b, " · avancée le %s", x.Last.Format("02/01/2006"))
		}
		if named {
			fmt.Fprintf(&b, " · space %s", x.sp.Name)
		}
		fmt.Fprintf(&b, "\n  → %d. %s", pos, x.Title)
		if x.Length != "" {
			fmt.Fprintf(&b, " (%s)", x.Length)
		}
		fmt.Fprintf(&b, " · %s\n", x.URL)
	}
	if n == 0 {
		return "Rien à suivre : aucune playlist commencée ou dont les vidéos sont chargées (voir list_videos)."
	}
	return fmt.Sprintf("%d à suivre\n%s", n, b.String())
}

// videoText writes what a video's page tells of it.
func videoText(v VideoInfo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s · %s", v.Title, orDash(v.Channel), clock(v.Length))
	if v.Published != "" {
		fmt.Fprintf(&b, " · publiée le %s", v.Published)
	}
	fmt.Fprintf(&b, "\nhttps://www.youtube.com/watch?v=%s\n", v.ID)
	if len(v.Chapters) > 0 {
		b.WriteString("\nChapitres :\n")
		for _, c := range v.Chapters {
			fmt.Fprintf(&b, "- %s %s\n", clock(c.At), c.Title)
		}
	}
	desc := strings.TrimSpace(v.Description)
	if desc == "" {
		desc = "(pas de description)"
	}
	fmt.Fprintf(&b, "\nDescription :\n%s\n", desc)
	return b.String()
}

func findSpace(lib *Library, name string) (*Space, error) {
	if name == "" {
		return lib.space(lib.Active), nil
	}
	for _, s := range lib.Spaces {
		if s.ID == name || strings.EqualFold(s.Name, name) || strings.EqualFold(strings.TrimSpace(s.Emoji+" "+s.Name), name) {
			return s, nil
		}
	}
	return nil, fmt.Errorf("pas de space %q (voir list_spaces)", name)
}

// findFolder finds a folder by ID, path ("Musique/Rap") or name.
func findFolder(sp *Space, name string) (*Folder, error) {
	if f := sp.folder(name); f != nil {
		return f, nil
	}
	if strings.Contains(name, "/") {
		parent := ""
		var f *Folder
		for _, part := range strings.Split(strings.Trim(name, "/"), "/") {
			f = nil
			for _, c := range sp.children(parent) {
				if strings.EqualFold(c.Name, strings.TrimSpace(part)) {
					f = sp.folder(c.ID)
				}
			}
			if f == nil {
				return nil, fmt.Errorf("pas de dossier %q (voir list_folders)", name)
			}
			parent = f.ID
		}
		return f, nil
	}
	var found []*Folder
	for _, f := range sp.Folders {
		if strings.EqualFold(f.Name, name) || strings.EqualFold(strings.TrimSpace(f.Emoji+" "+f.Name), name) {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("pas de dossier %q (voir list_folders)", name)
	case 1:
		return found[0], nil
	}
	return nil, fmt.Errorf("plusieurs dossiers s'appellent %q : donne le chemin ou l'ID", name)
}

func folderPath(sp *Space, id string) string {
	if id == "" {
		return "Non triées"
	}
	var names []string
	for _, f := range sp.path(id) {
		names = append(names, f.Name)
	}
	return strings.Join(names, "/")
}

func eachItem(sp *Space, ids []string, fn func(*Item)) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("il faut au moins un ID")
	}
	for _, id := range ids {
		if sp.item(id) == nil {
			return 0, fmt.Errorf("pas de playlist %q (voir list_playlists)", id)
		}
	}
	for _, id := range ids {
		fn(sp.item(id))
	}
	return len(ids), nil
}

func colorIndex(name string) int {
	for i, n := range folderColorNames {
		if strings.EqualFold(n, name) {
			return i
		}
	}
	return 6
}

func emojiPrefix(e string) string {
	if e == "" {
		return ""
	}
	return e + " "
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
