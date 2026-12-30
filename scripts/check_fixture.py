"""离线检查虚构家谱测试输入，不作为家庭档案导入器。"""

import argparse
from graphlib import CycleError, TopologicalSorter
import json
from pathlib import Path
import sys
from uuid import UUID


DEFAULT_FIXTURE = Path(__file__).resolve().parents[1] / "contracts/fixtures/family.json"


def require(condition, field, message):
    if not condition:
        raise ValueError(f"{field}: {message}")


def require_text(value, field):
    require(isinstance(value, str) and value.strip(), field, "需要非空文本")


def check_id(record, path, seen):
    field = f"{path}.id"
    value = record.get("id")
    require_text(value, field)
    try:
        key = UUID(value)
    except ValueError:
        raise ValueError(f"{field}: 需要有效的 UUID") from None
    require(key not in seen, field, "重复的 UUID")
    seen.add(key)


def check_date(date, path):
    require(isinstance(date, dict), path, "需要日期对象")
    precision = date.get("precision")
    require(precision in ("unknown", "circa-year"), f"{path}.precision", "未知精度")

    # 样例只保存已知精度，约略年份不补月日，未知日期不填推测值。
    allowed = {"precision"}
    if precision == "circa-year":
        allowed.update(("year", "original"))
        year = date.get("year")
        require(type(year) is int and 1 <= year <= 9999, f"{path}.year", "需要有效年份")
        require_text(date.get("original"), f"{path}.original")
    for key in date:
        require(key in allowed, f"{path}.{key}", "与日期精度不符")


def check_parents(people, positions):
    graph = TopologicalSorter()
    for i, person in enumerate(people):
        parents = person.get("parentIds")
        path = f"people[{i}].parentIds"
        require(isinstance(parents, list), path, "需要父母 ID 列表")
        seen = set()
        for j, parent in enumerate(parents):
            field = f"{path}[{j}]"
            require(isinstance(parent, str) and parent in positions, field, "找不到人物")
            require(parent not in seen, field, "重复的父母引用")
            seen.add(parent)
        graph.add(person["id"], *parents)

    try:
        graph.prepare()
    except CycleError as error:
        # 拓扑排序返回父到子的环，定位形成闭环的最后一条父母引用。
        parent, child = error.args[1][-2:]
        i = positions[child]
        j = people[i]["parentIds"].index(parent)
        raise ValueError(f"people[{i}].parentIds[{j}]: 存在祖先环") from None


def validate(data):
    require(isinstance(data, dict), "$", "需要 JSON 对象")
    require(data.get("synthetic") is True, "synthetic", "只接受明确标记的虚构样例")
    people = data.get("people")
    events = data.get("events")
    require(isinstance(people, list) and people, "people", "需要非空人物列表")
    require(isinstance(events, list) and events, "events", "需要非空事件列表")

    seen = set()
    positions = {}
    for i, person in enumerate(people):
        path = f"people[{i}]"
        require(isinstance(person, dict), path, "需要人物对象")
        check_id(person, path, seen)
        require_text(person.get("name"), f"{path}.name")
        positions[person["id"]] = i
    check_parents(people, positions)

    for i, event in enumerate(events):
        path = f"events[{i}]"
        require(isinstance(event, dict), path, "需要事件对象")
        check_id(event, path, seen)
        require_text(event.get("title"), f"{path}.title")
        person = event.get("personId")
        require(isinstance(person, str) and person in positions, f"{path}.personId", "找不到人物")
        check_date(event.get("date"), f"{path}.date")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("fixture", nargs="?", type=Path, default=DEFAULT_FIXTURE)
    args = parser.parse_args()
    try:
        data = json.loads(args.fixture.read_text(encoding="utf-8"))
        validate(data)
    except json.JSONDecodeError as error:
        sys.exit(f"JSON 格式错误，行 {error.lineno} 列 {error.colno}")
    except UnicodeDecodeError:
        sys.exit("JSON 必须使用 UTF-8 编码")
    except OSError as error:
        sys.exit(f"读取样例失败：{error.strerror}")
    except ValueError as error:
        sys.exit(str(error))
    print(f"虚构样例校验通过，共 {len(data['people'])} 人，{len(data['events'])} 条事件。")


if __name__ == "__main__":
    main()
