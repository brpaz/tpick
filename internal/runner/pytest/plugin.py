"""Writes collected tests and their outcomes as JSON lines to $TESTER_REPORT."""

import json
import os

_config = None


def _emit(**record):
    # Under pytest-xdist the controller receives every report, so workers stay quiet.
    if hasattr(_config, "workerinput"):
        return
    with open(os.environ["TESTER_REPORT"], "a", encoding="utf-8") as report:
        report.write(json.dumps(record) + "\n")


def _split(nodeid):
    path, _, name = nodeid.partition("::")
    return os.path.realpath(os.path.join(str(_config.rootpath), path)), name


def pytest_configure(config):
    global _config
    _config = config


def pytest_collection_finish(session):
    if not session.config.option.collectonly:
        return
    for item in session.items:
        _, name = _split(item.nodeid)
        _emit(
            type="test",
            file=os.path.realpath(str(item.path)),
            name=name,
            line=(item.location[1] or 0) + 1,
        )


def pytest_collectreport(report):
    if report.failed:
        path, _ = _split(report.nodeid)
        _emit(type="result", file=path, name="", status="failed", output=report.longreprtext)


def pytest_runtest_logreport(report):
    # Setup and teardown only matter when they change the outcome.
    if report.when != "call" and report.passed:
        return
    path, name = _split(report.nodeid)
    crash = getattr(report.longrepr, "reprcrash", None)
    output = ""
    if report.failed:
        captured = "".join(f"--- {title} ---\n{text}\n" for title, text in report.sections)
        output = report.longreprtext + "\n" + captured
    _emit(
        type="result",
        file=path,
        name=name,
        status=report.outcome,
        duration=report.duration,
        output=output,
        line=crash.lineno if crash and os.path.realpath(str(crash.path)) == path else 0,
    )
