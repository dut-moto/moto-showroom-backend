#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
project=${MOTO_PROXY_TEST_PROJECT:-moto-showroom-proxy}
compose=(docker compose -p "$project" -f compose.yaml -f compose.proxy.yaml)
stopped_service=
stop_pid=
lock_dir=
failed_services=0

fail() {
    printf '测试失败：%s\n' "$*" >&2
    exit 1
}

cleanup() {
    local result=$?
    trap - EXIT
    trap '' INT TERM
    if [[ -n "$stop_pid" ]]; then
        wait "$stop_pid" || true
    fi
    if [[ -n "$stopped_service" ]]; then
        printf '恢复 %s ...\n' "$stopped_service" >&2
        if ! "${compose[@]}" start --wait --wait-timeout 60 "$stopped_service"; then
            printf '恢复失败：请检查 %s 项目中的 %s。\n' "$project" "$stopped_service" >&2
            if [[ "$result" -eq 0 ]]; then
                result=1
            fi
        fi
    fi
    if [[ -n "$lock_dir" ]]; then
        rmdir "$lock_dir" || true
    fi
    exit "$result"
}

trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

probe_bikes() {
    local response status
    if ! response=$(curl --noproxy '*' --silent --show-error --max-time 5 \
        --write-out '\n%{http_code}' "$origin/api/v1/app/bikes?page=1&pageSize=1"); then
        return 1
    fi
    status=${response##*$'\n'}
    if [[ "$status" != 200 ]]; then
        printf '车型列表返回 HTTP %s，预期为 200。\n' "$status" >&2
        return 1
    fi
    jq -e '.code == 0 and .data.page == 1 and .data.pageSize == 1 and (.data.list | type == "array")' \
        <<<"${response%$'\n'*}" >/dev/null
}

container_state() {
    docker inspect --format '{{.State.Status}}{{with .State.Health}} {{.Status}}{{end}}' "$1"
}

instance_address() {
    docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1"
}

check_distribution() {
    local since log attempt address_a address_b
    address_a=$(instance_address "$app_a")
    address_b=$(instance_address "$app_b")
    [[ -n "$address_a" && -n "$address_b" && "$address_a" != "$address_b" ]] ||
        fail '无法取得两个不同的 Go 实例地址'
    since=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    for attempt in {1..12}; do
        probe_bikes || fail '两个实例运行期间，车型列表探测失败'
        log=$("${compose[@]}" logs --no-color --since "$since" nginx)
        if grep -Fq "GET /api/v1/app/bikes 200 upstream=$address_a:8080 status=200" <<<"$log" &&
           grep -Fq "GET /api/v1/app/bikes 200 upstream=$address_b:8080 status=200" <<<"$log"; then
            printf '已确认 Nginx 分别转发到 app-a 和 app-b。\n'
            return
        fi
        sleep 1
    done
    fail '未在 Nginx 日志中看到两个实例分别处理成功的请求'
}

check_failover() {
    local service=$1 container=$2 survivor=$3
    local attempt transition_misses=0 stopped_misses=0

    stopped_service=$service
    printf '\n停止 %s，开始连续探测车型列表。\n' "$service"
    "${compose[@]}" stop "$service" &
    stop_pid=$!
    while kill -0 "$stop_pid" 2>/dev/null; do
        probe_bikes || transition_misses=$((transition_misses + 1))
        sleep 0.25
    done
    wait "$stop_pid" || fail "无法停止 $service"
    stop_pid=

    [[ "$(container_state "$container")" == exited* ]] || fail "$service 没有停止"
    [[ "$(container_state "$survivor")" == 'running healthy' ]] || fail "$service 停止后，另一实例未保持健康"
    for attempt in {1..5}; do
        probe_bikes || stopped_misses=$((stopped_misses + 1))
        sleep 1
    done
    if ((transition_misses + stopped_misses == 0)); then
        printf '%s 已停机，Nginx 探测均通过。\n' "$service"
    else
        printf '%s 停机切换时有 %s 次探测失败，停机后有 %s 次。\n' \
            "$service" "$transition_misses" "$stopped_misses" >&2
        failed_services=$((failed_services + 1))
    fi

    "${compose[@]}" start --wait --wait-timeout 60 "$service" || fail "无法恢复 $service"
    stopped_service=
    check_distribution
}

for dependency in docker curl jq; do
    command -v "$dependency" >/dev/null || fail "缺少 $dependency"
done

[[ "$project" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || fail 'Compose 项目名称无效'
lock_path="${TMPDIR:-/tmp}/motoshowroom-nginx-failover-$project.lock"
mkdir "$lock_path" || fail "项目已有停机测试在运行，或存在上次中断留下的锁 $lock_path"
lock_dir=$lock_path

app_a=$("${compose[@]}" ps --quiet app-a)
app_b=$("${compose[@]}" ps --quiet app-b)
[[ -n "$app_a" && "$(container_state "$app_a")" == 'running healthy' ]] || fail 'app-a 未在运行或不健康'
[[ -n "$app_b" && "$(container_state "$app_b")" == 'running healthy' ]] || fail 'app-b 未在运行或不健康'
binding=$("${compose[@]}" port nginx 80)
[[ "$binding" =~ ^127\.0\.0\.1:[0-9]+$ ]] || fail 'Nginx 没有发布到本机回环端口'
origin="http://$binding"

printf '测试项目 %s，入口 %s。\n' "$project" "$origin"
check_distribution
check_failover app-a "$app_a" "$app_b"
check_failover app-b "$app_b" "$app_a"
((failed_services == 0)) || fail "有 $failed_services 个停机场景出现探测失败，两实例均已恢复"
printf '\n通过：两个 Go 实例分别停机时，Nginx 均能提供车型列表；两实例均已恢复。\n'
