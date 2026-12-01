"""Descriptor contract for feature 322 @AC-3/@AC-2: deprecations keep their field numbers and the
timeframe string fields gain a common.v1.Timeframe sibling."""

from gen.analysis.v1 import analysis_pb2
from gen.common.v1 import common_pb2
from gen.indicators.v1 import indicators_pb2
from gen.marketdata.v1 import marketdata_pb2
from gen.trading.v1 import trading_pb2

TIMEFRAME_ENUM = "xstockstrat.common.v1.Timeframe"


def _assert_deprecated_field(message, name, number):
    field = message.DESCRIPTOR.fields_by_name[name]
    assert field.number == number
    assert field.GetOptions().deprecated is True


def _assert_timeframe_enum_field(message, number):
    field = message.DESCRIPTOR.fields_by_name["timeframe_enum"]
    assert field.number == number
    assert field.enum_type.full_name == TIMEFRAME_ENUM


def test_compute_indicator_request_timeframe_deprecated_with_enum_sibling():
    _assert_deprecated_field(indicators_pb2.ComputeIndicatorRequest, "timeframe", 6)
    _assert_timeframe_enum_field(indicators_pb2.ComputeIndicatorRequest, 7)


def test_batch_get_bars_request_timeframe_deprecated_with_enum_sibling():
    _assert_deprecated_field(marketdata_pb2.BatchGetBarsRequest, "timeframe", 2)
    _assert_timeframe_enum_field(marketdata_pb2.BatchGetBarsRequest, 7)


def test_snapshot_offline_positions_request_user_id_deprecated():
    _assert_deprecated_field(trading_pb2.SnapshotOfflinePositionsRequest, "user_id", 2)


def test_opportunity_sparkline_deprecated():
    _assert_deprecated_field(analysis_pb2.Opportunity, "sparkline", 17)


def test_common_decimal_and_error_messages_deprecated():
    assert common_pb2.Decimal.DESCRIPTOR.GetOptions().deprecated is True
    assert common_pb2.Error.DESCRIPTOR.GetOptions().deprecated is True
