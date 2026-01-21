# 将 PostgreSQL 迁移到 follower1 节点

## 问题
- 当前 PV 绑定在 `leader` 节点
- Pod 需要调度到 `follower1` 节点
- `local-path` 存储要求 PV 和 Pod 在同一节点

## 解决方案

### 方案 1: 删除并重新创建（数据不重要）

```bash
# 1. 删除 StatefulSet（会自动删除 Pod）
kubectl delete statefulset netdisk-postgresql -n netdisk

# 2. 删除 PVC（会同时删除绑定的 PV）
kubectl delete pvc data-netdisk-postgresql-0 -n netdisk

# 3. 等待 PVC 和 PV 完全删除
kubectl get pvc -n netdisk
kubectl get pv | grep postgres

# 4. 重新部署（PVC 会在 follower1 节点创建）
cd deploy/postgres
just deploy
```

### 方案 2: 数据迁移（数据重要）

```bash
# 1. 备份数据
kubectl exec -it netdisk-postgresql-0 -n netdisk -- pg_dump -U myuser netdisk > backup.sql

# 2. 删除 StatefulSet 和 PVC
kubectl delete statefulset netdisk-postgresql -n netdisk
kubectl delete pvc data-netdisk-postgresql-0 -n netdisk

# 3. 重新部署
cd deploy/postgres
just deploy

# 4. 等待 Pod 就绪
kubectl wait --for=condition=ready pod/netdisk-postgresql-0 -n netdisk --timeout=5m

# 5. 恢复数据
kubectl exec -i netdisk-postgresql-0 -n netdisk -- psql -U myuser netdisk < backup.sql
```

### 方案 3: 保持当前节点（如果不需要迁移）

如果不需要迁移到 follower1，可以修改 `helm/postgres/values.yaml`：

```yaml
affinity:
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
      - matchExpressions:
        - key: kubernetes.io/hostname
          operator: In
          values:
          - leader  # 改回 leader
```

## 验证

部署后验证 Pod 和 PV 在同一节点：

```bash
# 检查 Pod 所在节点
kubectl get pod netdisk-postgresql-0 -n netdisk -o wide

# 检查 PV 的节点亲和性
kubectl get pv $(kubectl get pvc data-netdisk-postgresql-0 -n netdisk -o jsonpath='{.spec.volumeName}') -o yaml | grep -A 5 nodeAffinity
```

