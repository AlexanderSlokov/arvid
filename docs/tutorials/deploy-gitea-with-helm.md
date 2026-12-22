# Deploy Gitea with Helm

In this tutorial, you install Gitea in a Kind cluster with its Helm chart. Arvid opens the ports of Gitea on your computer. At the end, you open Gitea in a browser and push a repository over HTTP and SSH. You do not use `kubectl port-forward`.

The tutorial takes approximately 15 minutes. Most of this time is the download of the images.

## What you need

- Docker. We tested with Docker Desktop on Windows 11 with the WSL 2 backend.
- [Kind](https://kind.sigs.k8s.io/), `kubectl`, [Helm](https://helm.sh/), and Git.
- A copy of this repository. Run all commands from its root directory.
- Ports 80, 2222, and 3000 on `127.0.0.1` must be free.

## Step 1: Make a cluster and start Arvid

If Arvid runs already, go to step 2.

1. Make a cluster. The first cluster also makes the `kind` Docker network.

   ```sh
   kind create cluster --name midgard
   ```

2. Start Arvid.

   ```sh
   docker compose up -d --build
   ```

3. Make sure that the three Arvid containers run.

   ```sh
   docker compose ps
   ```

   The list shows `guard`, `cloud-provider-kind`, and `exposer`.

## Step 2: Make the Gateway

The Gateway `apps` gives one HTTP port, port 80, to all applications. Each application gets its own name that ends in `.localhost`.

1. Apply the Gateway.

   ```sh
   kubectl apply -f examples/gateway.yaml
   ```

2. Read the events of the Gateway.

   ```sh
   kubectl describe gateway apps
   ```

   After a few seconds, the event `PortsOpen` shows `127.0.0.1:80/tcp`.

## Step 3: Install Gitea

The values in [examples/gitea/values.yaml](../../examples/gitea/values.yaml) make Gitea small enough for a laptop:

- SQLite replaces PostgreSQL HA, and memory caches replace Valkey Cluster. One Pod is sufficient.
- The Services `gitea-http` and `gitea-ssh` are of the type `LoadBalancer`, so Arvid opens their ports.
- An HTTPRoute connects the name `gitea.localhost` to the Gateway `apps`.
- The administrator is `arvid` with the password `arvid-test-123`.

Do not use these values for real data.

1. Add the Helm repository of Gitea.

   ```sh
   helm repo add gitea https://dl.gitea.com/charts/
   helm repo update
   ```

2. Install the chart.

   ```sh
   helm install gitea gitea/gitea --version 12.7.0 --namespace gitea --create-namespace --values examples/gitea/values.yaml
   ```

3. Monitor the Pods. Push `Ctrl+C` when the Gitea Pod shows `1/1 Running`.

   ```sh
   kubectl --namespace gitea get pods --watch
   ```

## Step 4: Make sure that Arvid opened the ports

1. Read the events that Arvid wrote.

   ```sh
   kubectl --namespace gitea get events --field-selector source=arvid
   ```

2. Make sure that you see two `PortsOpen` events:

   | Object | Address on your computer |
   |---|---|
   | Service `gitea-http` | `127.0.0.1:3000/tcp` |
   | Service `gitea-ssh` | `127.0.0.1:2222/tcp` |

   Arvid opens each port approximately 2 seconds after the Service gets an address.

The HTTPRoute does not get its own port. It uses port 80 of the Gateway `apps`.

## Step 5: Open Gitea

1. Open <http://gitea.localhost> in a browser.
2. Sign in as `arvid` with the password `arvid-test-123`.
3. Make a repository with the name `test`.

You can also open <http://127.0.0.1:3000>. Gitea can show a warning on this address, because its configured address (`ROOT_URL`) is `http://gitea.localhost/`.

## Step 6: Push over HTTP

1. Clone the repository.

   ```sh
   git clone http://gitea.localhost/arvid/test.git
   ```

   If Git cannot find `gitea.localhost`, use `http://127.0.0.1:3000/arvid/test.git`.

2. Add a file and push it. Git asks for the user name and the password.

   ```sh
   cd test
   echo "Hello from Kind" > README.md
   git add README.md
   git commit -m "Add README"
   git push
   ```

3. Refresh the repository page in the browser. The page shows `README.md`.

## Step 7: Push over SSH

1. In Gitea, go to **Settings** > **SSH / GPG Keys**, and add your public SSH key.

2. Clone the repository over SSH.

   ```sh
   git clone ssh://git@localhost:2222/arvid/test.git test-ssh
   ```

3. Make sure that the clone has `README.md`.

## What you did

- Helm made two `LoadBalancer` Services and one HTTPRoute.
- cloud-provider-kind gave each Service an address in the `kind` network.
- Arvid opened each address on `127.0.0.1` of your computer, and wrote an event about it.
- You did not run `kubectl port-forward`, and you did not change the settings of your computer.

## Known limits

- **Ingress**: Do not set `ingress.enabled` in the chart. cloud-provider-kind then makes a second Gateway for port 80. The newer Gateway does not get the port and gets a `PortsNotOpen` event. [BACKLOG.md](../../BACKLOG.md) has the task that will let Gateways share port 80.
- **Client address**: Gitea does not see the address of your computer. Its log shows an address in the cluster, such as `10.244.0.1`.
- **Restart**: The data of Gitea stays when the computer or Docker restarts, because it is on a volume in the Kind node. The Gateway can fail for some seconds after a restart, and then Arvid repairs it. When you delete the cluster, you delete the data.
- **LAN**: To open Gitea to other devices, set `ARVID_LAN_ADDRESS` and add the annotation `arvid.internal/scope=lan` to `gitea-ssh` and to the Gateway `apps`. The Gateway then opens all of its applications to the LAN. Refer to the [README](../../README.md#permit-access-from-the-lan). We have not tested this function from a second device.

## If a step fails

- Read the events of an object with `kubectl describe`, for example `kubectl --namespace gitea describe service gitea-http`.
- Read the log of Arvid with `docker compose logs exposer`.

## Remove Gitea

```sh
helm uninstall gitea --namespace gitea
kubectl delete namespace gitea
```

Arvid closes the ports 3000 and 2222 when the Services go away. The Gateway `apps` stays. To remove it too, run `kubectl delete -f examples/gateway.yaml`.
