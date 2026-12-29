package com.fanjv.netproxy.feature.dashboard.presentation

import com.fanjv.netproxy.core.module.TrafficSample
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.text
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.fanjv.netproxy.core.ui.component.AppContentCard
import com.fanjv.netproxy.core.ui.theme.isInDarkTheme
import com.fanjv.netproxy.shared.resources.Res
import com.fanjv.netproxy.shared.resources.dashboard_download
import com.fanjv.netproxy.shared.resources.dashboard_upload
import com.fanjv.netproxy.shared.resources.service_status
import org.jetbrains.compose.resources.stringResource
import top.yukonga.miuix.kmp.basic.BasicComponent
import top.yukonga.miuix.kmp.basic.Switch
import top.yukonga.miuix.kmp.basic.Text
import top.yukonga.miuix.kmp.theme.MiuixTheme
import top.yukonga.miuix.kmp.theme.MiuixTheme.colorScheme

/** 服务状态、实时速率与最近流量趋势。 */
@Composable
fun SpeedChartCard(
    downloadSpeed: String,
    uploadSpeed: String,
    trafficSamples: List<TrafficSample>,
    statusSummary: String,
    isRunning: Boolean,
    serviceControlEnabled: Boolean,
    modifier: Modifier = Modifier,
    onToggleService: () -> Unit = {},
) {
    AppContentCard(modifier = modifier.fillMaxWidth()) {
        Column {
            val statusTitle = stringResource(Res.string.service_status)
            BasicComponent(
                title = statusTitle,
                summary = statusSummary,
                endActions = {
                    Switch(
                        checked = isRunning,
                        onCheckedChange = { if (serviceControlEnabled) onToggleService() },
                        enabled = serviceControlEnabled,
                        modifier = Modifier.semantics { contentDescription = statusTitle },
                    )
                },
            )
            AnimatedVisibility(
                visible = isRunning,
                enter = expandVertically() + fadeIn(),
                exit = shrinkVertically() + fadeOut()
            ) {
                val dark = isInDarkTheme()
                val downloadColor = if (dark) Color(0xFF8ABFFF) else Color(0xFF1765BB)
                val uploadColor = if (dark) Color(0xFF79DDB5) else Color(0xFF16765A)
                Column(
                    modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        SpeedLabel(stringResource(Res.string.dashboard_download), downloadSpeed, downloadColor, Modifier.weight(1f))
                        SpeedLabel(stringResource(Res.string.dashboard_upload), uploadSpeed, uploadColor, Modifier.weight(1f))
                    }
                    SpeedChart(trafficSamples, downloadColor, uploadColor, Modifier.fillMaxWidth().height(84.dp))
                }
            }
        }
    }
}

@Composable
private fun SpeedLabel(label: String, value: String, color: Color, modifier: Modifier) {
    val valueStyle = MiuixTheme.textStyles.headline2
    Column(modifier, verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Spacer(Modifier.size(7.dp).background(color, CircleShape))
            Text(label, style = MiuixTheme.textStyles.body2, color = colorScheme.onSurfaceVariantSummary,
                maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
        Text(
            text = value,
            color = colorScheme.onSurface,
            style = valueStyle,
            maxLines = 1,
            autoSize = TextAutoSize.StepBased(minFontSize = 12.sp, maxFontSize = valueStyle.fontSize),
        )
    }
}

@Composable
private fun SpeedChart(
    trafficSamples: List<TrafficSample>,
    downloadColor: Color,
    uploadColor: Color,
    modifier: Modifier,
) {
    val geometry = remember(trafficSamples) { trafficChartGeometry(trafficSamples) }
    val gridColor = colorScheme.onSurfaceVariantActions.copy(alpha = 0.14f)
    Spacer(modifier.drawWithCache {
        val stroke = Stroke(width = 2.dp.toPx(), cap = StrokeCap.Round, join = StrokeJoin.Round)
        val gridStroke = 1.dp.toPx()
        // 采样或尺寸变化时才重建曲线；滚动和玻璃层重绘复用路径。
        val download = trafficLine(geometry.download, size)
        val upload = trafficLine(geometry.upload, size)
        fun area(line: Path) = Path().apply {
            addPath(line)
            lineTo(size.width, size.height)
            lineTo(0f, size.height)
            close()
        }
        val downloadArea = area(download)
        val uploadArea = area(upload)
        val downloadFill = Brush.verticalGradient(listOf(downloadColor.copy(alpha = 0.2f), Color.Transparent))
        val uploadFill = Brush.verticalGradient(listOf(uploadColor.copy(alpha = 0.15f), Color.Transparent))
        onDrawBehind {
            for (index in 1..3) {
                val y = size.height * index / 4f
                drawLine(gridColor, Offset(0f, y), Offset(size.width, y), gridStroke)
            }
            drawPath(downloadArea, downloadFill)
            drawPath(uploadArea, uploadFill)
            drawPath(download, downloadColor, style = stroke)
            drawPath(upload, uploadColor, style = stroke)
        }
    })
}

private fun trafficLine(points: List<Offset>, size: Size): Path = Path().apply {
    val first = points.first()
    moveTo(first.x * size.width, (1f - first.y) * size.height)
    var current = points[1]
    for (index in 2..points.lastIndex) {
        val next = points[index]
        val midpoint = (current + next) / 2f
        quadraticTo(
            current.x * size.width, (1f - current.y) * size.height,
            midpoint.x * size.width, (1f - midpoint.y) * size.height,
        )
        current = next
    }
    lineTo(current.x * size.width, (1f - current.y) * size.height)
}

/** 仪表盘中的单行摘要。 */
@Composable
fun InfoRow(title: String, content: String, compactContent: String? = null) {
    val valueStyle = MiuixTheme.textStyles.body2
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(16.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        Text(
            title,
            modifier = Modifier.weight(1f),
            style = MiuixTheme.textStyles.body1,
            maxLines = if (compactContent == null) Int.MAX_VALUE else 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text(
            compactContent ?: content,
            modifier = Modifier.weight(if (compactContent == null) 1.4f else 2f)
                .then(if (compactContent == null) Modifier else Modifier.clearAndSetSemantics {
                    text = AnnotatedString(content)
                }),
            textAlign = TextAlign.End,
            style = valueStyle,
            autoSize = compactContent?.let { TextAutoSize.StepBased(minFontSize = 11.sp, maxFontSize = valueStyle.fontSize) },
            maxLines = if (compactContent == null) Int.MAX_VALUE else 1,
            overflow = TextOverflow.Ellipsis,
            color = colorScheme.onSurfaceVariantActions
        )
    }
}
