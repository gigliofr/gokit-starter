# Messa online su geniuscrafters.it

Procedura usata per quota-zero, da ripetere per ogni app nuova. Tutto resta a
costo zero: Atlas M0, Cloudflare Free, Coolify sul Raspberry, Grafana Cloud Free.
Nei passi sotto `<app>` è il nome dell'app, ad esempio `mia-app`.

## 1. MongoDB Atlas

1. Crea un **progetto dedicato** `<app>` con un cluster **M0 (Free)**.
2. **Database Access**, due utenti, entrambi limitati a *Cluster0* (Restrict Access):
   - `<app>`: Specific Privileges `readWrite@<app>` → finisce in `MONGODB_URI`;
   - `backup`: Specific Privileges `read@<app>` → finisce in atlas-backup.
   Elimina l'utente amministratore creato dalla configurazione automatica.
3. **Network Access**: lascia solo l'IP del Raspberry con commento
   `auto: server coolify` (così lo aggiorna atlas-ip-updater).
4. **Identity & Access → Applications**: invita la chiave API `atlas-ip-updater`
   con il solo ruolo *Project Network Access Manager*.

## 2. Coolify

1. *New Resource → Git Repository (with GitHub App)* → repo dell'app, branch `main`,
   build pack **Dockerfile**, porta **8080**.
2. Nome `<app>`, dominio `http://<app>.geniuscrafters.it` (protocollo **http**: TLS lo fa Cloudflare).
3. Variabili: copia `.env.example`, con `ENVIRONMENT=production` e
   `APP_BASE_URL=https://<app>.geniuscrafters.it`. I segreti li incolli tu:
   `MONGODB_URI`, `SESSION_SECRET`, `RESEND_API_KEY`, `OPS_TELEGRAM_*`.
4. Se l'app salva file, aggiungi un volume persistente (es. `/data/uploads`).
5. Servizio **atlas-ip-updater** → compose: aggiungi l'ID del progetto Atlas a
   `ATLAS_PROJECT_IDS`, poi Restart.
6. Servizio **atlas-backup** → compose: aggiungi
   `'BACKUP_<n>=<app>|${MONGO_URI_<APP>}'` (e, per i file, il volume in sola
   lettura + `FILES_<n>=<app>-uploads|/files/<app>`), incolla la stringa
   dell'utente `backup` in `MONGO_URI_<APP>`, poi Restart.

## 3. Cloudflare

Tunnel **Raspberry-Home-dev** → *Routes → Add route → Published application*:
sottodominio `<app>`, dominio `geniuscrafters.it`, service `http://192.168.68.82:80`.
Il record DNS si crea da solo.

## 4. Monitoraggio

1. **Uptime Kuma**: *Duplica* un monitor esistente, URL
   `https://<app>.geniuscrafters.it/api/v1/health`, ogni 60 secondi, notifica Telegram.
2. **Grafana**: i log arrivano da soli con `job="<app>"`. Aggiungi `<app>` alla regex
   della regola *App: errori MongoDB* (vedi `grafana-alert.json`).
3. Controlla in Loki che le righe siano JSON con email e IP mascherati.

## 5. Verifiche finali

- `https://<app>.geniuscrafters.it/healthz` risponde `{"status":"ok","db":"ok"}`.
- `/privacy` mostra titolare e responsabile corretti.
- La notte dopo, nel log di atlas-backup: `OK <app>: …, N collezioni` e `0 falliti`.
